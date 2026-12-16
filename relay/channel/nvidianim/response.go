package nvidianim

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
)

const maxResponseSize = 128 << 20

func badResponse(message string) *types.NewAPIError {
	return types.NewOpenAIError(errors.New(message), types.ErrorCodeBadResponseBody, http.StatusBadGateway)
}

func (a *Adaptor) DoResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (any, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		return nil, badResponse("empty NVIDIA NIM response")
	}
	_, ep := common.NvidiaNIMEndpoint(info.UpstreamModelName)
	if ep == constant.EndpointTypeOpenAI {
		return a.Adaptor.DoResponse(c, resp, info)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize+1))
	plainTranscript := ep == constant.EndpointTypeAudioTranscriptions && resp.Header.Get("Content-Type") == "text/plain"
	if err != nil || (len(body) == 0 && !plainTranscript) || len(body) > maxResponseSize {
		return nil, badResponse("empty, unreadable or oversized NVIDIA NIM response")
	}
	if resp.StatusCode == http.StatusAccepted {
		return nil, badResponse("upstream request pending, synchronous result unavailable")
	}
	contentType := "application/json"
	usage := &dto.Usage{}
	switch ep {
	case constant.EndpointTypeAudioEnhance, constant.EndpointTypeAudioSpeech:
		contentType = resp.Header.Get("Content-Type")
	case constant.EndpointTypeAudioTranscriptions:
		if plainTranscript {
			contentType = "text/plain"
		}
	default:
		if ep == constant.EndpointType3D && !bytes.HasPrefix(bytes.TrimSpace(body), []byte("{")) {
			contentType = "application/octet-stream"
			if bytes.HasPrefix(body, []byte("PK\x03\x04")) {
				contentType = "application/zip"
			} else if bytes.HasPrefix(body, []byte("glTF")) {
				contentType = "model/gltf-binary"
			} else if resp.Header.Get("Content-Type") != "application/octet-stream" {
				return nil, badResponse("invalid NVIDIA binary response")
			}
			break
		}
		var fields map[string]json.RawMessage
		if common.Unmarshal(body, &fields) != nil || len(fields) == 0 || len(fields["error"]) > 0 && string(fields["error"]) != "null" {
			return nil, badResponse("invalid NVIDIA NIM JSON response")
		}
		if raw, ok := fields["usage"]; ok && string(raw) != "null" {
			if common.Unmarshal(raw, usage) != nil {
				return nil, badResponse("invalid NVIDIA usage")
			}
			usage.PromptTokens = max(usage.PromptTokens, usage.InputTokens)
			usage.CompletionTokens = max(usage.CompletionTokens, usage.OutputTokens)
			if min(usage.InputTokens, usage.OutputTokens, usage.TotalTokens, usage.PromptTokens, usage.CompletionTokens) < 0 || usage.CompletionTokens > math.MaxInt-usage.PromptTokens {
				return nil, badResponse("invalid NVIDIA token count")
			}
			usage.TotalTokens = usage.PromptTokens + usage.CompletionTokens
			usage.UsageSource = "upstream"
		}
		switch ep {
		case constant.EndpointTypeSystemOne:
			if !bytes.HasPrefix(fields["answers"], []byte("{")) {
				return nil, badResponse("missing System One answers")
			}
		case constant.EndpointTypeCuOpt:
			if !bytes.HasPrefix(fields["response"], []byte("{")) {
				return nil, badResponse("missing cuOpt response")
			}
		case constant.EndpointTypePredictions:
			if !bytes.HasPrefix(fields["predictions"], []byte("[")) {
				return nil, badResponse("missing Kumo predictions")
			}
		case constant.EndpointTypeOCR, constant.EndpointTypeLayout, constant.EndpointTypeEmbeddings:
			if !bytes.HasPrefix(fields["data"], []byte("[")) {
				return nil, badResponse("missing NVIDIA data")
			}
		case constant.EndpointTypeParse:
			if len(fields["content"]) == 0 {
				return nil, badResponse("missing parsed content")
			}
		case constant.EndpointTypeModerations:
			var result struct {
				Jailbreak *bool    `json:"jailbreak"`
				Score     *float64 `json:"score"`
			}
			if common.Unmarshal(body, &result) != nil || result.Jailbreak == nil || result.Score == nil {
				return nil, badResponse("invalid jailbreak detection response")
			}
			// The signed NVIDIA score is not an OpenAI probability.
			item := map[string]any{"flagged": *result.Jailbreak, "categories": map[string]bool{"jailbreak": *result.Jailbreak}, "category_scores": map[string]float64{"jailbreak": *result.Score}, "category_applied_input_types": map[string][]string{"jailbreak": {"text"}}}
			body, err = common.Marshal(map[string]any{"id": "modr-" + c.GetString(common.RequestIdKey), "model": info.OriginModelName, "results": []any{item}})
		case constant.EndpointTypeJinaRerank:
			var ranks []struct {
				Index int     `json:"index"`
				Logit float64 `json:"logit"`
			}
			req, ok := info.Request.(*dto.RerankRequest)
			if !ok || common.Unmarshal(fields["rankings"], &ranks) != nil || len(ranks) == 0 {
				return nil, badResponse("invalid NVIDIA rankings")
			}
			if req.TopN != nil && *req.TopN > 0 {
				ranks = ranks[:min(len(ranks), *req.TopN)]
			}
			results := make([]dto.RerankResponseResult, 0, len(ranks))
			for _, rank := range ranks {
				if rank.Index < 0 || rank.Index >= len(req.Documents) {
					return nil, badResponse("invalid rerank index")
				}
				result := dto.RerankResponseResult{Index: rank.Index, RelevanceScore: 1 / (1 + math.Exp(-rank.Logit))}
				if req.GetReturnDocuments() {
					doc := req.Documents[rank.Index]
					if s, ok := doc.(string); ok {
						doc = dto.RerankDocument{Text: s}
					}
					result.Document = doc
				}
				results = append(results, result)
			}
			body, err = common.Marshal(map[string]any{"results": results, "model": info.OriginModelName, "usage": fields["usage"]})
		case constant.EndpointTypeImageGeneration, constant.EndpointType3D:
			var artifacts []struct {
				Base64       string `json:"base64"`
				FinishReason string `json:"finishReason"`
			}
			if common.Unmarshal(fields["artifacts"], &artifacts) != nil || len(artifacts) != 1 || artifacts[0].Base64 == "" || artifacts[0].FinishReason != "SUCCESS" {
				return nil, badResponse("NVIDIA returned no successful artifact")
			}
			if ep == constant.EndpointType3D {
				break
			}
			body, err = common.Marshal(map[string]any{"created": time.Now().Unix(), "data": []any{map[string]string{"b64_json": artifacts[0].Base64}}})
		}
		if err != nil {
			return nil, badResponse("cannot convert NVIDIA response")
		}
	}
	// Most NIM services report no tokens. Like other adaptors, settle on the
	// request estimate that pre-consume reserved; a per-call price still wins.
	if usage.UsageSource == "" {
		usage.PromptTokens = info.GetEstimatePromptTokens()
		usage.TotalTokens = usage.PromptTokens
	}
	c.Header("Content-Type", contentType)
	if _, err = c.Writer.Write(body); err != nil {
		return nil, types.NewError(err, types.ErrorCodeDoRequestFailed, types.ErrOptionWithSkipRetry())
	}
	return usage, nil
}
