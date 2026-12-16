package nvidianim

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/relay/channel/nvidianim/rpc"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const (
	recognize          = "/nvidia.riva.asr.RivaSpeechRecognition/Recognize"
	streamingRecognize = "/nvidia.riva.asr.RivaSpeechRecognition/StreamingRecognize"
	synthesize         = "/nvidia.riva.tts.RivaSpeechSynthesis/Synthesize"
	translate          = "/nvidia.riva.nmt.RivaTranslation/TranslateText"
	bnr                = "/nvidia.ai4m.bnr.v1.BNR/EnhanceAudio"
	studioVoice        = "/nvidia.ai4m.studiovoice.v1.StudioVoice/EnhanceAudio"
)

type function struct{ id, method, language string }

// Public NVCF function IDs identify the hosted model behind each shared RPC.
var functions = map[string]function{
	"nvidia/bnr":                                 {"c95bfe76-c553-4975-bc18-8ef9d6e2666b", bnr, ""},
	"nvidia/studiovoice":                         {"3f0aeba3-6d91-4465-b8cc-cc2aef355186", studioVoice, ""},
	"nvidia/magpie-tts-multilingual":             {"877104f7-e885-42b9-8de8-f6e4c6303969", synthesize, "en-US"},
	"resembleai/chatterbox-multilingual-tts":     {"ddacc747-1269-4fab-bfd9-8f593dead106", synthesize, "en-US"},
	"nvidia/conformer-ctc-asr":                   {"50124cf2-fb60-4a8c-9d25-d85b85199526", streamingRecognize, "es-US"},
	"nvidia/nemotron-asr-streaming":              {"bb0837de-8c7b-481f-9ec8-ef5663e9c1fa", streamingRecognize, "en-US"},
	"nvidia/parakeet-1.1b-rnnt-multilingual-asr": {"71203149-d3b7-4460-8231-1be2543a1fca", streamingRecognize, "en-US"},
	"nvidia/parakeet-ctc-0.6b-asr":               {"d8dd4e9b-fbf5-4fb0-9dba-8cf436c8d965", streamingRecognize, "en-US"},
	"nvidia/parakeet-ctc-0.6b-es":                {"a9eeee8f-b509-4712-b19d-194361fa5f31", streamingRecognize, "es-US"},
	"nvidia/parakeet-ctc-0.6b-vi":                {"f3dff2bb-99f9-403d-a5f1-f574a757deb0", streamingRecognize, "vi-VN"},
	"nvidia/parakeet-ctc-0.6b-zh-cn":             {"9add5ef7-322e-47e0-ad7a-5653fb8d259b", streamingRecognize, "zh-CN"},
	"nvidia/parakeet-ctc-0.6b-zh-tw":             {"8473f56d-51ef-473c-bb26-efd4f5def2bf", streamingRecognize, "zh-TW"},
	"nvidia/parakeet-ctc-1.1b-asr":               {"1598d209-5e27-4d3c-8079-4751568b1081", streamingRecognize, "en-US"},
	"nvidia/parakeet-tdt-0.6b":                   {"2b940e91-a70e-4483-a958-d50408b96589", recognize, "en-GB"},
	"nvidia/parakeet-tdt-0.6b-v2":                {"d3fe9151-442b-4204-a70d-5fcc597fd610", recognize, "en-US"},
	"openai/whisper-large-v3":                    {"b702f636-f60c-4a3d-a6f4-f3568c13bd7d", recognize, "en"},
	"nvidia/riva-translate-1.6b":                 {"0778f2eb-b64d-45e7-acae-7dd9b9b35b4d", translate, ""},
}

func (a *Adaptor) grpcRequest(c *gin.Context, info *relaycommon.RelayInfo, model string, body io.Reader) (*http.Response, error) {
	host := "grpc.nvcf.nvidia.com:443"
	if base := baseURL(info); base != "" {
		u, err := url.Parse(base)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
			return nil, errors.New("NIM gRPC requires an HTTPS host without a path")
		}
		host = u.Host
	}
	if u, err := url.Parse("//" + host); err == nil && u.Port() == "" {
		host = net.JoinHostPort(u.Hostname(), "443")
	}
	target := "dns:///" + host
	options := []grpc.DialOption{grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12})), grpc.WithDisableRetry(), grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(maxResponseSize))}
	if info.ChannelSetting.Proxy != "" {
		dial, err := service.ProxyDialContext(info.ChannelSetting.Proxy)
		if err != nil {
			return nil, err
		}
		// Hand the host name to the proxy so socks5h and CONNECT resolve it there.
		target = "passthrough:///" + host
		options = append(options, grpc.WithContextDialer(func(ctx context.Context, address string) (net.Conn, error) {
			return dial(ctx, "tcp", address)
		}))
	}
	conn, err := grpc.NewClient(target, options...)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx := c.Request.Context()
	if common.RelayTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(common.RelayTimeout)*time.Second)
		defer cancel()
	}
	fn := functions[model]
	ctx = metadata.NewOutgoingContext(ctx, metadata.Pairs("authorization", "Bearer "+info.ApiKey, "function-id", fn.id))
	data, typ, err := invoke(ctx, conn, fn, c, info, body)
	code := http.StatusOK
	if err != nil {
		var input *InputError
		if errors.As(err, &input) {
			return nil, err
		}
		// Preserve retry and key rotation semantics without logging provider
		// diagnostics that may contain audio, text or credential details.
		switch status.Code(err) {
		case codes.Unauthenticated:
			code = http.StatusUnauthorized
		case codes.PermissionDenied:
			code = http.StatusForbidden
		case codes.InvalidArgument:
			code = http.StatusBadRequest
		case codes.NotFound:
			code = http.StatusNotFound
		case codes.ResourceExhausted:
			code = http.StatusTooManyRequests
		case codes.DeadlineExceeded:
			code = http.StatusGatewayTimeout
		case codes.Unavailable:
			code = http.StatusServiceUnavailable
		default:
			code = http.StatusBadGateway
		}
		data, _ = common.Marshal(map[string]any{"error": map[string]string{"message": "NVIDIA NVCF: " + status.Code(err).String(), "type": "upstream_error"}})
		typ = "application/json"
	}
	return &http.Response{StatusCode: code, Body: io.NopCloser(bytes.NewReader(data)), Header: http.Header{"Content-Type": {typ}}}, nil
}

func invoke(ctx context.Context, conn grpc.ClientConnInterface, fn function, c *gin.Context, info *relaycommon.RelayInfo, body io.Reader) ([]byte, string, error) {
	switch fn.method {
	case translate:
		var req rpc.TranslateRequest
		if common.DecodeJson(body, &req) != nil || len(req.Texts) == 0 || req.SourceLanguage == "" || req.TargetLanguage == "" {
			return nil, "", invalid("texts, source_language and target_language are required")
		}
		var res rpc.Translations
		if err := conn.Invoke(ctx, translate, &req, &res); err != nil {
			return nil, "", err
		}
		if len(res.Translations) != len(req.Texts) {
			return nil, "", errors.New("incomplete translation")
		}
		data, err := common.Marshal(&res)
		return data, "application/json", err
	case synthesize:
		var r dto.AudioRequest
		if common.DecodeJson(body, &r) != nil || strings.TrimSpace(r.Input) == "" {
			return nil, "", invalid("input text required")
		}
		if r.Stream != nil && *r.Stream {
			return nil, "", invalid("streaming speech is not supported")
		}
		if r.ResponseFormat != "" && r.ResponseFormat != "wav" && r.ResponseFormat != "pcm" {
			return nil, "", invalid("response_format must be wav or pcm")
		}
		if r.Voice == "" {
			r.Voice = "Magpie-Multilingual.EN-US.Aria"
			if fn.id == functions["resembleai/chatterbox-multilingual-tts"].id {
				r.Voice = "Chatterbox-Multilingual.en-US.Male"
			}
		}
		lang := fn.language
		if len(r.Language) > 0 && common.Unmarshal(r.Language, &lang) != nil {
			return nil, "", invalid("language must be a string")
		}
		req := &rpc.Synthesis{Text: r.Input, VoiceName: r.Voice, LanguageCode: lang, SampleRateHz: 24000, Encoding: 1}
		var res rpc.Audio
		if err := conn.Invoke(ctx, synthesize, req, &res); err != nil {
			return nil, "", err
		}
		if len(res.Audio) == 0 {
			return nil, "", errors.New("no synthesized audio")
		}
		if r.ResponseFormat == "pcm" {
			return res.Audio, "audio/pcm", nil
		}
		return pcmWAV(res.Audio, 24000), "audio/wav", nil
	}
	var data []byte
	var err error
	enhance := fn.method == bnr || fn.method == studioVoice
	hz := uint32(16000)
	if enhance {
		hz = 48000
	}
	if info.IsChannelTest {
		data = pcmWAV(make([]byte, hz*2), hz)
	} else {
		data, _, err = readUpload(c, "file")
		if err != nil {
			return nil, "", err
		}
	}
	pcm, err := wavPCM(data, hz)
	if err != nil {
		return nil, "", err
	}
	if enhance {
		var out bytes.Buffer
		err = exchange(ctx, conn, fn.method, func(s grpc.ClientStream) error {
			for len(data) > 0 {
				n := min(len(data), 65536)
				if err := s.SendMsg(&rpc.Audio{Audio: data[:n]}); err != nil {
					return err
				}
				data = data[n:]
			}
			return nil
		}, func(s grpc.ClientStream) error {
			var res rpc.Audio
			if err := s.RecvMsg(&res); err != nil {
				return err
			}
			if out.Len()+len(res.Audio) > maxResponseSize {
				return errors.New("oversized audio")
			}
			_, err := out.Write(res.Audio)
			return err
		})
		if err == nil && out.Len() == 0 {
			err = errors.New("empty audio")
		}
		return out.Bytes(), "audio/wav", err
	}
	var r dto.AudioRequest
	if common.DecodeJson(body, &r) != nil {
		return nil, "", invalid("invalid ASR request")
	}
	if r.ResponseFormat != "" && r.ResponseFormat != "json" && r.ResponseFormat != "text" {
		return nil, "", invalid("response_format must be json or text")
	}
	lang := fn.language
	if len(r.Language) > 0 && common.Unmarshal(r.Language, &lang) != nil {
		return nil, "", invalid("language must be a string")
	}
	config := &rpc.Config{LanguageCode: lang, Encoding: 1, SampleRateHertz: 16000, MaxAlternatives: 1, AudioChannelCount: 1, EnableAutomaticPunctuation: true}
	var transcript strings.Builder
	collect := func(res *rpc.Recognition) error {
		for _, item := range res.Results {
			if len(item.Alternatives) == 0 {
				continue
			}
			text := strings.TrimSpace(item.Alternatives[0].Transcript)
			if text == "" {
				continue
			}
			if transcript.Len()+len(text) > maxResponseSize {
				return errors.New("transcript too large")
			}
			if transcript.Len() > 0 {
				transcript.WriteByte(' ')
			}
			transcript.WriteString(text)
		}
		return nil
	}
	if fn.method == recognize {
		var res rpc.Recognition
		err = conn.Invoke(ctx, recognize, &rpc.RecognizeRequest{Config: config, Audio: pcm}, &res)
		if err == nil {
			err = collect(&res)
		}
	} else {
		err = exchange(ctx, conn, fn.method, func(s grpc.ClientStream) error {
			if err := s.SendMsg(&rpc.StreamRequest{Request: &rpc.StreamRequest_StreamingConfig{StreamingConfig: &rpc.StreamingConfig{Config: config}}}); err != nil {
				return err
			}
			for len(pcm) > 0 {
				n := min(5120, len(pcm))
				if err := s.SendMsg(&rpc.StreamRequest{Request: &rpc.StreamRequest_AudioContent{AudioContent: pcm[:n]}}); err != nil {
					return err
				}
				pcm = pcm[n:]
			}
			return nil
		}, func(s grpc.ClientStream) error {
			var res rpc.Recognition
			if err := s.RecvMsg(&res); err != nil {
				return err
			}
			return collect(&res)
		})
	}
	if err != nil {
		return nil, "", err
	}
	if r.ResponseFormat == "text" {
		return []byte(transcript.String()), "text/plain", nil
	}
	data, err = common.Marshal(map[string]string{"text": transcript.String()})
	return data, "application/json", err
}

// Read while sending so neither side blocks on the HTTP/2 flow-control
// window. Cancel before joining the sender on upstream failure.
func exchange(ctx context.Context, conn grpc.ClientConnInterface, method string, send, receive func(grpc.ClientStream) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := conn.NewStream(ctx, &grpc.StreamDesc{ClientStreams: true, ServerStreams: true}, method)
	if err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() {
		err := send(stream)
		if err == nil {
			err = stream.CloseSend()
		}
		if err != nil && !errors.Is(err, io.EOF) {
			cancel()
		}
		done <- err
	}()
	for {
		err = receive(stream)
		if err != nil {
			break
		}
	}
	cancel()
	sent := <-done
	if !errors.Is(err, io.EOF) {
		return err
	}
	return sent
}
