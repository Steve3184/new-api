package dto

import (
	"encoding/json"
	"maps"
	"net/http"

	"github.com/QuantumNous/new-api/relaykit/types"
)

// DeepSeekToolsRequest is a DeepSeek tool API request under /v1/tools/:
// Search, Fetch and TTS send JSON, OCR and ASR upload a file as
// multipart/form-data. The body names no model; Model holds the routing
// name. RawBody preserves a JSON body so it is forwarded with unknown fields
// intact; a multipart body stays in the gateway's body storage and is
// forwarded unchanged.
type DeepSeekToolsRequest struct {
	Model   string          `json:"model,omitempty"`
	RawBody json.RawMessage `json:"-"`
	// Multipart reports a multipart/form-data upload (OCR and ASR).
	Multipart bool `json:"-"`
	// BillingUnits estimates the unit quantities the call bills, keyed by
	// billing variable, such as the characters a TTS request synthesizes.
	BillingUnits map[string]int `json:"-"`
}

func (r *DeepSeekToolsRequest) GetTokenCountMeta() *types.TokenCountMeta {
	// An uploaded document or recording is not text to count.
	if r.Multipart {
		return &types.TokenCountMeta{TokenType: types.TokenTypeTokenizer}
	}
	return &types.TokenCountMeta{
		CombineText: string(r.RawBody),
		TokenType:   types.TokenTypeTokenizer,
	}
}

func (r *DeepSeekToolsRequest) IsStream(_ *http.Request) bool {
	return false
}

func (r *DeepSeekToolsRequest) SetModelName(modelName string) {
	if modelName != "" {
		r.Model = modelName
	}
}

// EstimatedBillingUnits returns the unit quantities pre-consume reserves.
func (r *DeepSeekToolsRequest) EstimatedBillingUnits() map[string]int {
	return maps.Clone(r.BillingUnits)
}
