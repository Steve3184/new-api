package dto

import (
	"encoding/json"
	"maps"

	"github.com/QuantumNous/new-api/relaykit/relayconvert/kitutil"
	"github.com/QuantumNous/new-api/relaykit/types"
)

// NvidiaNIMRequest holds native fields without rounding table IDs or
// normalizing nulls. Uploaded files remain in the host's body storage.
type NvidiaNIMRequest struct {
	BaseRequest
	Model  string                     `json:"model"`
	Fields map[string]json.RawMessage `json:"-"`
}

func (r *NvidiaNIMRequest) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := kitutil.Unmarshal(data, &fields); err != nil {
		return err
	}
	if raw, ok := fields["model"]; ok {
		if err := kitutil.Unmarshal(raw, &r.Model); err != nil {
			return err
		}
		delete(fields, "model")
	}
	r.Fields = fields
	return nil
}

func (r NvidiaNIMRequest) MarshalJSON() ([]byte, error) {
	fields := make(map[string]json.RawMessage, len(r.Fields)+1)
	maps.Copy(fields, r.Fields)
	model, err := kitutil.Marshal(r.Model)
	if err != nil {
		return nil, err
	}
	fields["model"] = model
	return kitutil.Marshal(fields)
}

func (r *NvidiaNIMRequest) SetModelName(name string) { r.Model = name }

func (r *NvidiaNIMRequest) GetTokenCountMeta() *types.TokenCountMeta {
	// Avoid tokenizing inline images and audio.
	var text string
	if v, ok := r.Fields["prompt"]; ok {
		text = string(v)
	}
	if v, ok := r.Fields["texts"]; ok {
		text = string(v)
	}
	if v, ok := r.Fields["context"]; ok {
		text = string(v) + " " + string(r.Fields["predict"])
	}
	return &types.TokenCountMeta{TokenType: types.TokenTypeTokenizer, CombineText: text}
}
