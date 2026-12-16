package constant

import "github.com/QuantumNous/new-api/relaykit/types"

// EndpointType moved to types with the conversion kit; aliases keep host
// code compiling unchanged.
type EndpointType = types.EndpointType

const (
	EndpointTypeOpenAI                = types.EndpointTypeOpenAI
	EndpointTypeOpenAIResponse        = types.EndpointTypeOpenAIResponse
	EndpointTypeOpenAIResponseCompact = types.EndpointTypeOpenAIResponseCompact
	EndpointTypeOpenAIAlphaSearch     = types.EndpointTypeOpenAIAlphaSearch
	EndpointTypeDeepSeekToolsSearch   = types.EndpointTypeDeepSeekToolsSearch
	EndpointTypeDeepSeekToolsFetch    = types.EndpointTypeDeepSeekToolsFetch
	EndpointTypeDeepSeekToolsOCR      = types.EndpointTypeDeepSeekToolsOCR
	EndpointTypeDeepSeekToolsASR      = types.EndpointTypeDeepSeekToolsASR
	EndpointTypeDeepSeekToolsTTS      = types.EndpointTypeDeepSeekToolsTTS
	EndpointTypeAnthropic             = types.EndpointTypeAnthropic
	EndpointTypeGemini                = types.EndpointTypeGemini
	EndpointTypeJinaRerank            = types.EndpointTypeJinaRerank
	EndpointTypeImageGeneration       = types.EndpointTypeImageGeneration
	EndpointTypeEmbeddings            = types.EndpointTypeEmbeddings
	EndpointTypeOpenAIVideo           = types.EndpointTypeOpenAIVideo
	EndpointType3D                    = types.EndpointType3D
	EndpointTypeSystemOne             = types.EndpointTypeSystemOne
	EndpointTypeModerations           = types.EndpointTypeModerations
	EndpointTypePredictions           = types.EndpointTypePredictions
	EndpointTypeOCR                   = types.EndpointTypeOCR
	EndpointTypeParse                 = types.EndpointTypeParse
	EndpointTypeLayout                = types.EndpointTypeLayout
	EndpointTypeCuOpt                 = types.EndpointTypeCuOpt
	EndpointTypeTranslate             = types.EndpointTypeTranslate
	EndpointTypeAudioEnhance          = types.EndpointTypeAudioEnhance
	EndpointTypeAudioSpeech           = types.EndpointTypeAudioSpeech
	EndpointTypeAudioTranscriptions   = types.EndpointTypeAudioTranscriptions
)

// Model names the distributor assigns to the DeepSeek tool APIs under
// /v1/tools/, whose bodies carry no model. Channels serve the endpoints by
// listing them.
const (
	DeepSeekSearchModel = "deepseek-search"
	DeepSeekFetchModel  = "deepseek-fetch"
	DeepSeekOCRModel    = "deepseek-ocr"
	DeepSeekASRModel    = "deepseek-asr"
	DeepSeekTTSModel    = "deepseek-tts"
)
