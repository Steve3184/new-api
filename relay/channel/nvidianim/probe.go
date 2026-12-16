package nvidianim

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
)

func probeImage() []byte {
	img := image.NewGray(image.Rect(0, 0, 384, 256))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	for y := 64; y < 192; y++ {
		for x := 64; x < 320; x++ {
			if x%64 < 2 || y%32 < 2 {
				img.SetGray(x, y, color.Gray{Y: 0})
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// ProbeRequest supplies native examples where the generic OpenAI test
// payload would hit a different endpoint or omit mandatory fields.
func ProbeRequest(model string) dto.Request {
	model, ep := common.NvidiaNIMEndpoint(model)
	var sample string
	switch ep {
	case constant.EndpointTypePredictions:
		if model == "nvidia/kumo-tabular" {
			sample = tabularExample
		} else {
			sample = relationalExample
		}
	case constant.EndpointTypeCuOpt:
		sample = routingExample
	case constant.EndpointTypeTranslate:
		sample = `{"texts":["Hello"],"source_language":"en","target_language":"de"}`
	case constant.EndpointTypeOCR, constant.EndpointTypeLayout:
		sample = `{"input":[{"type":"image_url","url":"data:image/png;base64,` + base64.StdEncoding.EncodeToString(probeImage()) + `"}]}`
	case constant.EndpointType3D:
		sample = `{"image":"data:image/png;example_id,0","mode":"image","seed":0}`
	case constant.EndpointTypeParse, constant.EndpointTypeAudioEnhance:
		sample = "{}"
	case constant.EndpointTypeAudioSpeech, constant.EndpointTypeAudioTranscriptions:
		return &dto.AudioRequest{Model: model, Input: "Good morning."}
	case constant.EndpointTypeModerations:
		return &dto.GeneralOpenAIRequest{Model: model, Input: "How much water do roses need?"}
	case constant.EndpointTypeImageGeneration:
		size := "512x512"
		if model == "black-forest-labs/flux.2-klein-4b" {
			size = "768x768"
		}
		return &dto.ImageRequest{Model: model, Prompt: "A blue cup", Size: size, Extra: map[string]json.RawMessage{"steps": json.RawMessage("2")}}
	case constant.EndpointTypeOpenAI:
		if model == "fastino/gliner2-pii" {
			return &dto.GeneralOpenAIRequest{Model: model, Messages: []dto.Message{{Role: "user", Content: "Email test@example.com."}}}
		}
		if model == "nvidia/riva-translate-4b-instruct-v2" {
			return &dto.GeneralOpenAIRequest{Model: model, Messages: []dto.Message{{Role: "system", Content: "en-zh-cn"}, {Role: "user", Content: "Hello"}}}
		}
		return nil
	default:
		return nil
	}
	r := &dto.NvidiaNIMRequest{Model: model}
	if err := common.UnmarshalJsonStr(sample, &r.Fields); err != nil {
		return nil
	}
	return r
}

const tabularExample = `{
  "task": {"kind":"classification","target":{"column_name":"result","dtype":"string","classes":["no","yes"],"positive_class":"yes"}},
  "schema": {"instance_table":{"columns":{"id":{"dtype":"string","stype":"ID"},"visits":{"dtype":"int64","stype":"numerical"},"result":{"dtype":"string","stype":"categorical"}},"primary_key":"id"},"related_tables":{},"relationships":[]},
  "context": {"instance_table":{"format":"arrays","columns":["id","visits","result"],"rows":[["a",2,"no"],["b",15,"yes"],["c",1,"no"],["d",12,"yes"]]},"related_tables":{}},
  "predict": {"instance_table":{"format":"arrays","columns":["id","visits"],"rows":[["e",10]]},"related_tables":{}},
  "output": {"fields":["prediction","probabilities"]}
}`

const relationalExample = `{
  "task": {"kind":"binary_classification","target":{"column_name":"TARGET","dtype":"bool","classes":["false","true"],"positive_class":"true"},"entity_table_names":["accounts"],"anchor_time_column":"__kumo_anchor_time"},
  "schema": {"instance_table":{"columns":{"instance_id":{"dtype":"int64","stype":"ID","nullable":false},"__kumo_entity_ref_0":{"dtype":"int64","stype":"ID"},"__kumo_anchor_time":{"dtype":"timestamp[us]","stype":"timestamp","nullable":false},"TARGET":{"dtype":"bool","stype":"categorical"}},"primary_key":"instance_id"},"related_tables":{"accounts":{"columns":{"instance_id":{"dtype":"int64","stype":"ID","nullable":false},"account_id":{"dtype":"int64","nullable":false},"visits":{"dtype":"int64","stype":"numerical"}},"primary_key":["instance_id","account_id"]}},"relationships":[{"source_columns":["__kumo_entity_ref_0"],"target_table":"accounts","target_columns":["account_id"]}]},
  "output": {"fields":["prediction","probabilities"]},
  "context": {"instance_table":{"format":"arrays","columns":["instance_id","__kumo_entity_ref_0","__kumo_anchor_time","TARGET"],"rows":[[0,100,"2025-01-01T00:00:00.000000Z",false],[1,101,"2025-01-01T00:00:00.000000Z",true],[2,102,"2025-01-01T00:00:00.000000Z",false],[3,103,"2025-01-01T00:00:00.000000Z",true]]},"related_tables":{"accounts":{"format":"arrays","columns":["instance_id","account_id","visits"],"rows":[[0,100,1],[1,101,10],[2,102,2],[3,103,14]]}}},
  "predict": {"instance_table":{"format":"arrays","columns":["instance_id","__kumo_entity_ref_0","__kumo_anchor_time"],"rows":[[4,104,"2025-01-01T00:00:00.000000Z"]]},"related_tables":{"accounts":{"format":"arrays","columns":["instance_id","account_id","visits"],"rows":[[4,104,12]]}}}
}`

const routingExample = `{
  "action": "cuOpt_OptimizedRouting",
  "data": {"cost_matrix_data":{"data":{"0":[[0,2,5],[2,0,1],[5,1,0]]}},"fleet_data":{"vehicle_locations":[[0,0]],"vehicle_ids":["van"],"capacities":[[4]]},"task_data":{"task_locations":[1,2],"task_ids":["a","b"],"demand":[[1,2]]},"solver_config":{"time_limit":1}}
}`
