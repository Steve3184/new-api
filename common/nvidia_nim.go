package common

import (
	"maps"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/constant"
)

// NVIDIA's /v1/models omits the dedicated HTTP and NVCF services. Keep
// discovery, endpoint metadata and the relay allowlist in sync.
var nimEndpoints = map[string]constant.EndpointType{
	"microsoft/trellis":                             constant.EndpointType3D,
	"nvidia/bnr":                                    constant.EndpointTypeAudioEnhance,
	"nvidia/studiovoice":                            constant.EndpointTypeAudioEnhance,
	"nvidia/magpie-tts-multilingual":                constant.EndpointTypeAudioSpeech,
	"resembleai/chatterbox-multilingual-tts":        constant.EndpointTypeAudioSpeech,
	"nvidia/conformer-ctc-asr":                      constant.EndpointTypeAudioTranscriptions,
	"nvidia/nemotron-asr-streaming":                 constant.EndpointTypeAudioTranscriptions,
	"nvidia/parakeet-1.1b-rnnt-multilingual-asr":    constant.EndpointTypeAudioTranscriptions,
	"nvidia/parakeet-ctc-0.6b-asr":                  constant.EndpointTypeAudioTranscriptions,
	"nvidia/parakeet-ctc-0.6b-es":                   constant.EndpointTypeAudioTranscriptions,
	"nvidia/parakeet-ctc-0.6b-vi":                   constant.EndpointTypeAudioTranscriptions,
	"nvidia/parakeet-ctc-0.6b-zh-cn":                constant.EndpointTypeAudioTranscriptions,
	"nvidia/parakeet-ctc-0.6b-zh-tw":                constant.EndpointTypeAudioTranscriptions,
	"nvidia/parakeet-ctc-1.1b-asr":                  constant.EndpointTypeAudioTranscriptions,
	"nvidia/parakeet-tdt-0.6b":                      constant.EndpointTypeAudioTranscriptions,
	"nvidia/parakeet-tdt-0.6b-v2":                   constant.EndpointTypeAudioTranscriptions,
	"openai/whisper-large-v3":                       constant.EndpointTypeAudioTranscriptions,
	"fastino/gliner2-pii":                           constant.EndpointTypeOpenAI,
	"minimaxai/minimax-m3.1-flash":                  constant.EndpointTypeOpenAI,
	"moonshotai/kimi-k3.1-pro":                      constant.EndpointTypeOpenAI,
	"nvidia/nemotron-3-nano-omni-30b-a3b-reasoning": constant.EndpointTypeOpenAI,
	"nvidia/nemotron-3-ultra-550b-a55b":             constant.EndpointTypeOpenAI,
	"nvidia/nemotron-3.5-lightning-30b-a3b":         constant.EndpointTypeOpenAI,
	"nvidia/nemotron-3.5-super-vl-120b-a12b":        constant.EndpointTypeOpenAI,
	"nvidia/riva-translate-4b-instruct-v2":          constant.EndpointTypeOpenAI,
	"poolside/laguna-xs-2.1":                        constant.EndpointTypeOpenAI,
	"qwen/qwen4-35b-a3b":                            constant.EndpointTypeOpenAI,
	"stepfun-ai/step-5-preview":                     constant.EndpointTypeOpenAI,
	"thinkingmachines/inkling-2-mini":               constant.EndpointTypeOpenAI,
	"thinkingmachines/inkling-2-small":              constant.EndpointTypeOpenAI,
	"z-ai/glm-5.3-flash":                            constant.EndpointTypeOpenAI,
	"nvidia/cuopt":                                  constant.EndpointTypeCuOpt,
	"nvidia/nemotron-3.5-embed-1b":                  constant.EndpointTypeEmbeddings,
	"nvidia/nemotron-3.5-embed-8b":                  constant.EndpointTypeEmbeddings,
	"black-forest-labs/flux-3-image-klein":          constant.EndpointTypeImageGeneration,
	"black-forest-labs/flux.2-klein-4b":             constant.EndpointTypeImageGeneration,
	"nvidia/nemotron-graphic-elements-v1":           constant.EndpointTypeLayout,
	"nvidia/nemotron-page-elements-v3":              constant.EndpointTypeLayout,
	"nvidia/nemotron-table-structure-v1":            constant.EndpointTypeLayout,
	"nvidia/nemoguard-jailbreak-detect":             constant.EndpointTypeModerations,
	"baidu/paddleocr":                               constant.EndpointTypeOCR,
	"nvidia/nemotron-ocr-v1":                        constant.EndpointTypeOCR,
	"nvidia/nemotron-ocr-v2":                        constant.EndpointTypeOCR,
	"nvidia/nemotron-3.5-parse":                     constant.EndpointTypeParse,
	"nvidia/kumo-relational":                        constant.EndpointTypePredictions,
	"nvidia/kumo-tabular":                           constant.EndpointTypePredictions,
	"nvidia/nemotron-3.5-rerank-1b":                 constant.EndpointTypeJinaRerank,
	"nvidia/nemotron-3.5-rerank-8b":                 constant.EndpointTypeJinaRerank,
	"nvidia/nemotron-3.5-decision-8b":               constant.EndpointTypeSystemOne,
	"perplexity-ai/pplx-decider-v1.3":               constant.EndpointTypeSystemOne,
	"nvidia/riva-translate-1.6b":                    constant.EndpointTypeTranslate,
}

func NvidiaNIMModels() []string { return slices.Sorted(maps.Keys(nimEndpoints)) }

func NvidiaNIMEndpoint(model string) (string, constant.EndpointType) {
	if !strings.Contains(model, "/") {
		if _, ok := nimEndpoints["nvidia/"+model]; ok {
			model = "nvidia/" + model
		}
	}
	return model, nimEndpoints[model]
}

func NvidiaNIMSupportsPath(model, path string) bool {
	_, endpoint := NvidiaNIMEndpoint(model)
	info, ok := GetDefaultEndpointInfo(endpoint)
	return ok && info.Path == path
}
