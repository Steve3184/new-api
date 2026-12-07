package deepseek

import "github.com/QuantumNous/new-api/constant"

var ModelList = []string{
	"deepseek-flash", "deepseek-flash-none", "deepseek-flash-low", "deepseek-flash-max",
	"deepseek-v4-pro", "deepseek-v4-pro-none", "deepseek-v4-pro-low", "deepseek-v4-pro-max",
	constant.DeepSeekSearchModel, constant.DeepSeekFetchModel,
	constant.DeepSeekOCRModel, constant.DeepSeekASRModel, constant.DeepSeekTTSModel,
}

var ChannelName = "deepseek"

// Tool-price keys of the server-side searches and page fetches DeepSeek runs
// on its Anthropic and Responses endpoints. DeepSeek bills them as tokens,
// so their built-in price is zero; an operator may still price them.
const (
	SearchToolPriceKey = "deepseek_search"
	FetchToolPriceKey  = "deepseek_fetch"
)
