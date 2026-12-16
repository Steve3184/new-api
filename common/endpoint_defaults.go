package common

import "github.com/QuantumNous/new-api/constant"

// EndpointInfo 描述单个端点的默认请求信息
// path: 上游路径
// method: HTTP 请求方式，例如 POST/GET
// 目前均为 POST，后续可扩展
//
// json 标签用于直接序列化到 API 输出
// 例如：{"path":"/v1/chat/completions","method":"POST"}

type EndpointInfo struct {
	Path   string `json:"path"`
	Method string `json:"method"`
}

// defaultEndpointInfoMap 保存内置端点的默认 Path 与 Method
var defaultEndpointInfoMap = map[constant.EndpointType]EndpointInfo{
	constant.EndpointTypeOpenAI:                {Path: "/v1/chat/completions", Method: "POST"},
	constant.EndpointTypeOpenAIResponse:        {Path: "/v1/responses", Method: "POST"},
	constant.EndpointTypeOpenAIResponseCompact: {Path: "/v1/responses/compact", Method: "POST"},
	constant.EndpointTypeOpenAIAlphaSearch:     {Path: "/v1/alpha/search", Method: "POST"},
	constant.EndpointTypeDeepSeekToolsSearch:   {Path: "/v1/tools/search", Method: "POST"},
	constant.EndpointTypeDeepSeekToolsFetch:    {Path: "/v1/tools/fetch", Method: "POST"},
	constant.EndpointTypeDeepSeekToolsOCR:      {Path: "/v1/tools/ocr", Method: "POST"},
	constant.EndpointTypeDeepSeekToolsASR:      {Path: "/v1/tools/asr", Method: "POST"},
	constant.EndpointTypeDeepSeekToolsTTS:      {Path: "/v1/tools/tts", Method: "POST"},
	constant.EndpointTypeAnthropic:             {Path: "/v1/messages", Method: "POST"},
	constant.EndpointTypeGemini:                {Path: "/v1beta/models/{model}:generateContent", Method: "POST"},
	constant.EndpointTypeJinaRerank:            {Path: "/v1/rerank", Method: "POST"},
	constant.EndpointTypeImageGeneration:       {Path: "/v1/images/generations", Method: "POST"},
	constant.EndpointTypeEmbeddings:            {Path: "/v1/embeddings", Method: "POST"},
	constant.EndpointTypeSystemOne:             {Path: "/v1/systemone", Method: "POST"},
	constant.EndpointType3D:                    {Path: "/v1/3d", Method: "POST"},
	constant.EndpointTypeModerations:           {Path: "/v1/moderations", Method: "POST"},
	constant.EndpointTypePredictions:           {Path: "/v1/predictions", Method: "POST"},
	constant.EndpointTypeOCR:                   {Path: "/v1/ocr", Method: "POST"},
	constant.EndpointTypeParse:                 {Path: "/v1/parse", Method: "POST"},
	constant.EndpointTypeLayout:                {Path: "/v1/layout", Method: "POST"},
	constant.EndpointTypeCuOpt:                 {Path: "/v1/cuopt", Method: "POST"},
	constant.EndpointTypeTranslate:             {Path: "/v1/translate", Method: "POST"},
	constant.EndpointTypeAudioEnhance:          {Path: "/v1/audio/enhance", Method: "POST"},
	constant.EndpointTypeAudioSpeech:           {Path: "/v1/audio/speech", Method: "POST"},
	constant.EndpointTypeAudioTranscriptions:   {Path: "/v1/audio/transcriptions", Method: "POST"},
}

// GetDefaultEndpointInfo 返回指定端点类型的默认信息以及是否存在
func GetDefaultEndpointInfo(et constant.EndpointType) (EndpointInfo, bool) {
	info, ok := defaultEndpointInfoMap[et]
	return info, ok
}
