package nvidianim

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/relay/channel"
	"github.com/QuantumNous/new-api/relay/channel/openai"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/gin-gonic/gin"
)

type Adaptor struct {
	openai.Adaptor
	contentType string
}

func (a *Adaptor) GetModelList() []string { return common.NvidiaNIMModels() }
func (a *Adaptor) GetChannelName() string { return "NVIDIA NIM" }

// Validate the mapped ID as well as the public path, including for pinned
// channels. Neither incoming paths nor arbitrary model names become URLs.
func route(info *relaycommon.RelayInfo) (string, constant.EndpointType, error) {
	model, ep := common.NvidiaNIMEndpoint(info.UpstreamModelName)
	path, _, _ := strings.Cut(info.RequestURLPath, "?")
	if !common.NvidiaNIMSupportsPath(model, path) {
		return "", "", errors.New("unsupported NVIDIA NIM model or endpoint")
	}
	if ep != constant.EndpointTypeOpenAI && info.IsStream {
		return "", "", errors.New("this NVIDIA NIM endpoint does not support streaming")
	}
	return model, ep, nil
}

func (a *Adaptor) GetRequestURL(info *relaycommon.RelayInfo) (string, error) {
	model, ep, err := route(info)
	if err != nil {
		return "", err
	}
	host := "https://ai.api.nvidia.com"
	var path string
	switch ep {
	case constant.EndpointTypeOpenAI, constant.EndpointTypeEmbeddings, constant.EndpointTypeSystemOne:
		host = constant.ChannelBaseURLs[constant.ChannelTypeNvidiaNIM]
		endpoint, _ := common.GetDefaultEndpointInfo(ep)
		path = endpoint.Path
		if model == "perplexity-ai/pplx-decider-v1.3" {
			path = "/v1/decisions"
		}
	case constant.EndpointTypePredictions:
		path = "/v1/structured-data/" + model + "/predictions"
	case constant.EndpointTypeModerations:
		path = "/v1/security/" + model
	case constant.EndpointTypeLayout, constant.EndpointTypeOCR:
		path = "/v1/cv/" + model
	case constant.EndpointTypeParse:
		path = "/v1/retrieval/" + model + "/parse"
	case constant.EndpointTypeJinaRerank:
		path = "/v1/retrieval/" + model + "/reranking"
	case constant.EndpointTypeCuOpt:
		host = "https://optimize.api.nvidia.com"
		path = "/v1/" + model
	case constant.EndpointType3D, constant.EndpointTypeImageGeneration:
		path = "/v1/genai/" + model
	default:
		return "", errors.New("NVIDIA NIM model requires gRPC")
	}
	if base := baseURL(info); base != "" {
		host = base
	}
	return host + path, nil
}

func baseURL(info *relaycommon.RelayInfo) string {
	base := strings.TrimSuffix(strings.TrimRight(info.ChannelBaseUrl, "/"), "/v1")
	if base == constant.ChannelBaseURLs[constant.ChannelTypeNvidiaNIM] {
		return ""
	}
	return base
}

func (a *Adaptor) SetupRequestHeader(c *gin.Context, h *http.Header, info *relaycommon.RelayInfo) error {
	if err := a.Adaptor.SetupRequestHeader(c, h, info); err != nil {
		return err
	}
	if !info.IsStream {
		h.Set("Accept", "application/json")
	}
	if a.contentType != "" {
		h.Set("Content-Type", a.contentType)
	}
	return nil
}

func (a *Adaptor) ConvertOpenAIRequest(c *gin.Context, info *relaycommon.RelayInfo, r *dto.GeneralOpenAIRequest) (any, error) {
	model, ep, err := route(info)
	if err != nil {
		return nil, err
	}
	if ep != constant.EndpointTypeOpenAI {
		return nil, errors.New("expected a chat model")
	}
	r.Model = model
	if model == "fastino/gliner2-pii" {
		var options struct {
			Labels    []string `json:"labels,omitempty"`
			Threshold *float64 `json:"threshold,omitempty"`
		}
		if info.IsChannelTest {
			options.Labels = []string{"email"}
		} else if err := common.UnmarshalBodyReusableNoCopy(c, &options); err != nil {
			return nil, err
		}
		if info.IsStream {
			return nil, errors.New("PII extraction requires stream=false")
		}
		if len(options.Labels) == 0 {
			return nil, errors.New("labels are required for PII extraction")
		}
		payload := map[string]any{"model": model, "stream": false, "messages": r.Messages, "labels": options.Labels}
		if options.Threshold != nil {
			payload["threshold"] = *options.Threshold
		}
		return payload, nil
	}
	// NVIDIA reports streamed usage on request, but the embedded OpenAI
	// conversion drops stream_options for every channel type but its own.
	streamOptions := r.StreamOptions
	converted, err := a.Adaptor.ConvertOpenAIRequest(c, info, r)
	if err != nil {
		return nil, err
	}
	if request, ok := converted.(*dto.GeneralOpenAIRequest); ok {
		request.StreamOptions = streamOptions
	}
	return converted, nil
}

func (a *Adaptor) DoRequest(c *gin.Context, info *relaycommon.RelayInfo, body io.Reader) (any, error) {
	model, ep, err := route(info)
	if err != nil {
		return nil, err
	}
	if _, ok := functions[model]; ok {
		return a.grpcRequest(c, info, model, body)
	}
	if ep == constant.EndpointTypeParse {
		upload, err := parseDocument(c, info.IsChannelTest)
		if err != nil {
			return nil, err
		}
		a.contentType = upload.contentType
		body = bytes.NewReader(upload.data)
	}
	return channel.DoApiRequest(a, c, info, body)
}

// Payload converts the already validated client request without mutating it.
// Each retry can have a different model mapping and provider.
func Payload(c *gin.Context, info *relaycommon.RelayInfo) (any, error) {
	model, ep, err := route(info)
	if err != nil {
		return nil, err
	}
	switch r := info.Request.(type) {
	case *dto.SystemOneRequest:
		copy := *r
		copy.Model = model
		if raw := r.Extra["stream"]; len(raw) > 0 && string(raw) != "false" {
			return nil, errors.New("stream must be false")
		}
		return copy, nil
	case *dto.GeneralOpenAIRequest:
		input, ok := r.Input.(string)
		if !ok || strings.TrimSpace(input) == "" {
			return nil, errors.New("jailbreak detection requires one text input")
		}
		return map[string]string{"input": input}, nil
	case *dto.EmbeddingRequest:
		options := struct {
			*dto.EmbeddingRequest
			InputType string  `json:"input_type"`
			Modality  string  `json:"modality"`
			Truncate  *string `json:"truncate,omitempty"`
		}{InputType: "query", Modality: "text"}
		if !info.IsChannelTest {
			if err := common.UnmarshalBodyReusableNoCopy(c, &options); err != nil {
				return nil, err
			}
		}
		copy := *r
		copy.Model = model
		options.EmbeddingRequest = &copy
		return options, nil
	case *dto.RerankRequest:
		passages := make([]map[string]string, 0, len(r.Documents))
		for _, item := range r.Documents {
			text, ok := item.(string)
			if fields, isObject := item.(map[string]any); isObject {
				text, ok = fields["text"].(string)
			}
			if !ok {
				return nil, errors.New("documents must contain strings or text objects")
			}
			passages = append(passages, map[string]string{"text": text})
		}
		if r.TopN != nil && *r.TopN < 1 {
			return nil, errors.New("top_n must be positive")
		}
		return map[string]any{"model": model, "query": map[string]string{"text": r.Query}, "passages": passages}, nil
	case *dto.ImageRequest:
		if r.N != nil && *r.N != 1 {
			return nil, errors.New("NVIDIA FLUX supports n=1")
		}
		if r.ResponseFormat != "" && r.ResponseFormat != "b64_json" {
			return nil, errors.New("NVIDIA FLUX supports response_format=b64_json")
		}
		payload := map[string]any{"prompt": r.Prompt}
		if r.Size != "" && r.Size != "auto" {
			var w, h int
			if _, err := fmt.Sscanf(r.Size, "%dx%d", &w, &h); err != nil || w <= 0 || h <= 0 || fmt.Sprintf("%dx%d", w, h) != r.Size {
				return nil, errors.New("size must be WIDTHxHEIGHT")
			}
			payload["width"], payload["height"] = w, h
		}
		for _, key := range []string{"steps", "seed", "width", "height", "guidance", "negative_prompt"} {
			if raw, ok := r.Extra[key]; ok {
				payload[key] = raw
			}
		}
		return payload, nil
	case *dto.AudioRequest:
		return r, nil
	case *dto.NvidiaNIMRequest:
		f := maps.Clone(r.Fields)
		if f == nil {
			f = map[string]json.RawMessage{}
		}
		if raw, ok := f["stream"]; ok && string(raw) != "false" {
			return nil, errors.New("stream must be false")
		}
		delete(f, "stream")
		switch ep {
		case constant.EndpointTypePredictions:
			for _, key := range []string{"task", "schema", "context", "predict", "output"} {
				if !bytes.HasPrefix(bytes.TrimSpace(f[key]), []byte("{")) {
					return nil, fmt.Errorf("%s must be an object", key)
				}
			}
			f["model"], err = common.Marshal(strings.TrimPrefix(model, "nvidia/"))
		case constant.EndpointTypeOCR, constant.EndpointTypeLayout:
			var input []struct {
				Type string `json:"type"`
				URL  string `json:"url"`
			}
			if common.Unmarshal(f["input"], &input) != nil || len(input) == 0 {
				return nil, errors.New("input must contain image_url items")
			}
			for _, item := range input {
				if item.Type != "image_url" || item.URL == "" {
					return nil, errors.New("expected type=image_url and url")
				}
			}
		case constant.EndpointType3D:
			if len(f["image"]) == 0 && len(f["prompt"]) == 0 {
				return nil, errors.New("image or prompt is required for TRELLIS")
			}
		}
		return f, err
	default:
		return nil, errors.New("invalid NVIDIA NIM request")
	}
}
