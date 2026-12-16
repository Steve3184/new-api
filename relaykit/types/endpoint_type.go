package types

// EndpointType identifies a downstream API surface. Moved from constant so
// the conversion kit (dto/relayconvert) has no host imports; constant keeps
// aliases for host code.
type EndpointType string

const (
	EndpointTypeOpenAI                EndpointType = "openai"
	EndpointTypeOpenAIResponse        EndpointType = "openai-response"
	EndpointTypeOpenAIResponseCompact EndpointType = "openai-response-compact"
	EndpointTypeOpenAIAlphaSearch     EndpointType = "openai-alpha-search"
	EndpointTypeDeepSeekToolsSearch   EndpointType = "deepseek-tools-search"
	EndpointTypeDeepSeekToolsFetch    EndpointType = "deepseek-tools-fetch"
	EndpointTypeDeepSeekToolsOCR      EndpointType = "deepseek-tools-ocr"
	EndpointTypeDeepSeekToolsASR      EndpointType = "deepseek-tools-asr"
	EndpointTypeDeepSeekToolsTTS      EndpointType = "deepseek-tools-tts"
	EndpointTypeAnthropic             EndpointType = "anthropic"
	EndpointTypeGemini                EndpointType = "gemini"
	EndpointTypeJinaRerank            EndpointType = "jina-rerank"
	EndpointTypeImageGeneration       EndpointType = "image-generation"
	EndpointTypeEmbeddings            EndpointType = "embeddings"
	EndpointTypeOpenAIVideo           EndpointType = "openai-video"
	EndpointType3D                    EndpointType = "3d"
	EndpointTypeSystemOne             EndpointType = "systemone"
	EndpointTypeModerations           EndpointType = "moderations"
	EndpointTypePredictions           EndpointType = "predictions"
	EndpointTypeOCR                   EndpointType = "ocr"
	EndpointTypeParse                 EndpointType = "parse"
	EndpointTypeLayout                EndpointType = "layout"
	EndpointTypeCuOpt                 EndpointType = "cuopt"
	EndpointTypeTranslate             EndpointType = "translate"
	EndpointTypeAudioEnhance          EndpointType = "audio-enhance"
	EndpointTypeAudioSpeech           EndpointType = "audio-speech"
	EndpointTypeAudioTranscriptions   EndpointType = "audio-transcriptions"
)

// Finish reasons shared by the OpenAI-compatible response formats.
// Declared as vars (not consts) because converter code takes their address
// for *string finish-reason fields.
var (
	FinishReasonStop          = "stop"
	FinishReasonToolCalls     = "tool_calls"
	FinishReasonLength        = "length"
	FinishReasonFunctionCall  = "function_call"
	FinishReasonContentFilter = "content_filter"
)
