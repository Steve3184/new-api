package constant

const (
	APITypeOpenAI = iota
	APITypeAnthropic
	APITypePaLM
	APITypeBaidu
	APITypeZhipu
	APITypeAli
	APITypeXunfei
	APITypeAIProxyLibrary
	APITypeTencent
	APITypeGemini
	APITypeZhipuV4
	APITypeOllama
	APITypePerplexity
	APITypeAws
	APITypeCohere
	APITypeDify
	APITypeJina
	APITypeCloudflare
	APITypeSiliconFlow
	APITypeVertexAi
	APITypeMistral
	APITypeDeepSeek
	APITypeMokaAI
	APITypeVolcEngine
	APITypeBaiduV2
	APITypeOpenRouter
	APITypeXinference
	APITypeXai
	APITypeCoze
	APITypeJimeng
	APITypeMoonshot
	APITypeSubmodel
	APITypeMiniMax
	APITypeReplicate
	APITypeCodex
	APITypeAdvancedCustom
	APITypeUnrealSpeech
	APITypeSub2API
	APITypeNewAPI
	APITypeAgnes
	APITypeTypeSafe
	// APITypeProviderPlugin serves a task plugin channel (type 64) whose
	// plugin has relay routes; ChannelType2APIType never returns it.
	APITypeProviderPlugin
	APITypeNovelAI
	APITypeNvidiaNIM
	APITypeDummy // this one is only for count, do not add any channel after this
)
