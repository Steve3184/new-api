package relay

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildAlphaSearchRequestBodyPreservesUnknownFields(t *testing.T) {
	raw := []byte(`{
		"id":"req_1",
		"model":"gpt-5.1",
		"input":[{"role":"user","content":"hi"}],
		"commands":{"search_query":[{"q":"weather","recency":1}]},
		"settings":{"locale":"en"},
		"future_field":{"nested":true}
	}`)

	out, err := buildAlphaSearchRequestBody(raw, "gpt-5.1", "gpt-5.1-mapped")
	require.NoError(t, err)

	var body map[string]any
	require.NoError(t, common.Unmarshal(out, &body))
	assert.Equal(t, "gpt-5.1-mapped", body["model"])
	assert.Equal(t, "req_1", body["id"])
	require.Contains(t, body, "commands")
	require.Contains(t, body, "settings")
	require.Contains(t, body, "future_field")
	require.Contains(t, body, "input")

	commands, ok := body["commands"].(map[string]any)
	require.True(t, ok)
	require.Contains(t, commands, "search_query")

	future, ok := body["future_field"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, true, future["nested"])
}

func TestBuildAlphaSearchRequestBodyNoMappingKeepsRawBytes(t *testing.T) {
	raw := []byte(`{"model":"gpt-5.1","commands":{"search_query":[{"q":"x"}]},"future_field":1}`)
	out, err := buildAlphaSearchRequestBody(raw, "gpt-5.1", "gpt-5.1")
	require.NoError(t, err)
	assert.Equal(t, raw, out)
}

// A single model is rewritten where it stands. Routing reads the first
// "model" and most upstreams read the last, so a repeated model comes out as
// one member carrying the mapped value.
func TestBuildAlphaSearchRequestBodyRewritesModel(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{"single model keeps its place", `{"model":"gpt-5.1","input":[]}`, `{"model":"gpt-5.1-mapped","input":[]}`},
		{"repeated model collapses", `{"model":"gpt-5.1","input":[],"model":"gpt-5.5-pro"}`, `{"input":[],"model":"gpt-5.1-mapped"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := buildAlphaSearchRequestBody([]byte(tt.raw), "gpt-5.1", "gpt-5.1-mapped")
			require.NoError(t, err)
			assert.Equal(t, tt.want, string(out))
		})
	}
}

type recordedSettlement struct {
	settled  []int
	refunded bool
}

func (s *recordedSettlement) Settle(quota int) error {
	s.settled = append(s.settled, quota)
	return nil
}
func (s *recordedSettlement) Refund(*gin.Context)    { s.refunded = true }
func (*recordedSettlement) NeedsRefund() bool        { return false }
func (*recordedSettlement) GetPreConsumedQuota() int { return 0 }
func (*recordedSettlement) Reserve(int) error        { return nil }

func (*recordedSettlement) ReserveBeforeSubmit(int) error { return nil }

// The DeepSeek tool APIs follow /v1/alpha/search: the body, a multipart
// upload included, reaches /v1/tools/* unchanged and the response returns
// unchanged. With only the built-in prices, a response DeepSeek bills settles
// at the routing name's price and no tokens: one call for search results or
// page content, the pages OCR read, the seconds ASR heard rounded up, the
// characters TTS synthesized. A response DeepSeek does not bill (no results,
// an OCR error object in a 200 body, no audio) releases the reservation, an
// upstream error keeps its status, and a channel that cannot relay the
// endpoint fails retryably without sending anything.
func TestDeepSeekToolsHelper(t *testing.T) {
	setupRelayChannelDB(t)
	service.InitHttpClient()
	gin.SetMode(gin.TestMode)
	batch, logConsume := common.BatchUpdateEnabled, common.LogConsumeEnabled
	common.BatchUpdateEnabled, common.LogConsumeEnabled = true, false
	t.Cleanup(func() { common.BatchUpdateEnabled, common.LogConsumeEnabled = batch, logConsume })

	const search, fetch = "/v1/tools/search", "/v1/tools/fetch"
	const ocr, asr, tts = "/v1/tools/ocr", "/v1/tools/asr", "/v1/tools/tts"
	const results = `{"results":[{"title":"DeepSeek","url":"https://deepseek.com/","rerank_score":2.1}]}`
	const boundary = "deepseek-boundary"
	upload := func(field, filename, content string) string {
		return "--" + boundary + "\r\nContent-Disposition: form-data; name=\"purpose\"\r\n\r\ntext_recognition\r\n" +
			"--" + boundary + "\r\nContent-Disposition: form-data; name=\"" + field + "\"; filename=\"" + filename + "\"\r\n" +
			"Content-Type: application/octet-stream\r\n\r\n" + content + "\r\n--" + boundary + "--\r\n"
	}
	const ocrResult = "\n\n" + `{"id":"ocr-1","object":"ocr.result","purpose":"text_recognition","page_count":12,"pages":[{"index":0,"text":"Hello","finish_reason":"stop"}],"usage":{"input_tokens":10,"output_tokens":5,"total_tokens":15}}`
	const audio = "RIFF\x24\x00\x00\x00WAVEfmt "
	tests := []struct {
		name, path, body, response string
		multipart                  bool
		channelType, status        int
		settled                    []int
		refunded                   bool
	}{
		// 12 pages at $0.225 per 1,000, 500,000 quota per USD.
		{name: "ocr reads pages", path: ocr, body: upload("file", "report.pdf", "%PDF-1.7 binary"), multipart: true,
			response: ocrResult, channelType: constant.ChannelTypeDeepSeek, status: http.StatusOK, settled: []int{1350}},
		{name: "ocr failure after recognition started", path: ocr, body: upload("file", "report.pdf", "%PDF-1.7 binary"), multipart: true,
			response:    "\n" + `{"error":{"message":"OCR did not finish within 180 seconds","type":"gateway_timeout_error","param":null,"code":"timeout"}}`,
			channelType: constant.ChannelTypeDeepSeek, status: http.StatusOK, refunded: true},
		// 3,200 ms bills 4 seconds at $0.058 per hour.
		{name: "asr rounds a part second up", path: asr, body: upload("file", "speech.wav", audio), multipart: true,
			response: `{"request_id":"r1","text":"上海今天天气怎么样？","duration_ms":3200}`, channelType: constant.ChannelTypeDeepSeek, status: http.StatusOK, settled: []int{32}},
		// 你好 counts 4, the full-width comma and DeepSeek 9: 13 characters at
		// $0.225 per 10,000.
		{name: "tts synthesizes characters", path: tts, body: `{"text":"你好，DeepSeek","voice_id":"stella"}`,
			response: audio, channelType: constant.ChannelTypeDeepSeek, status: http.StatusOK, settled: []int{146}},
		{name: "tts without audio", path: tts, body: `{"text":"你好"}`,
			channelType: constant.ChannelTypeDeepSeek, status: http.StatusOK, refunded: true},
		{name: "search with results", path: search, body: `{"query":"deepseek","count":2,"future_field":{"nested":true}}`,
			response: results, channelType: constant.ChannelTypeDeepSeek, status: http.StatusOK, settled: []int{375}},
		{name: "search without results", path: search, body: `{"query":"site:none.invalid deepseek"}`,
			response: `{"results":[]}`, channelType: constant.ChannelTypeDeepSeek, status: http.StatusOK, refunded: true},
		{name: "fetch with page content", path: fetch, body: `{"url":"https://example.com/"}`,
			response: `{"title":"Example Domain","content":"# Example Domain"}`, channelType: constant.ChannelTypeDeepSeek, status: http.StatusOK, settled: []int{375}},
		{name: "fetch failure keeps its status", path: fetch, body: `{"url":"https://example.com/missing"}`,
			response:    `{"error":{"message":"failed to fetch URL","type":"not_found_error","param":null,"code":"invalid_request_error"}}`,
			channelType: constant.ChannelTypeDeepSeek, status: http.StatusNotFound},
		{name: "search through a New API channel", path: search, body: `{"query":"deepseek"}`,
			response: results, channelType: constant.ChannelTypeNewAPI, status: http.StatusOK, settled: []int{375}},
		{name: "channel without the endpoint", path: search, body: `{"query":"deepseek"}`, channelType: constant.ChannelTypeOpenAI},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var gotPath string
			var gotBody []byte
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				gotBody, _ = io.ReadAll(r.Body)
				w.Header().Set("Content-Type", map[bool]string{true: "audio/wav", false: "application/json"}[tc.path == tts])
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.response)
			}))
			t.Cleanup(upstream.Close)
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
			c.Request.Header.Set("Content-Type", "application/json")
			if tc.multipart {
				c.Request.Header.Set("Content-Type", "multipart/form-data; boundary="+boundary)
			}
			routingName := map[string]string{
				search: constant.DeepSeekSearchModel, fetch: constant.DeepSeekFetchModel,
				ocr: constant.DeepSeekOCRModel, asr: constant.DeepSeekASRModel, tts: constant.DeepSeekTTSModel,
			}[tc.path]
			common.SetContextKey(c, constant.ContextKeyOriginalModel, routingName)
			common.SetContextKey(c, constant.ContextKeyUsingGroup, "default")
			common.SetContextKey(c, constant.ContextKeyUserGroup, "default")
			common.SetContextKey(c, constant.ContextKeyChannelType, tc.channelType)
			common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, upstream.URL)
			common.SetContextKey(c, constant.ContextKeyChannelKey, "sk-test")

			request, err := helper.GetAndValidateRequest(c, types.RelayFormatDeepSeekTools)
			require.NoError(t, err)
			info, err := relaycommon.GenRelayInfo(c, types.RelayFormatDeepSeekTools, request, nil)
			require.NoError(t, err)
			info.BillingRequestInput = &billingexpr.RequestInput{Body: []byte(tc.body)}
			_, err = helper.ModelPriceHelper(c, info, 0, request.GetTokenCountMeta())
			require.NoError(t, err, "the routing name is priced out of the box")
			settlement := &recordedSettlement{}
			info.Billing = settlement

			apiErr := DeepSeekToolsHelper(c, info)
			if tc.status == 0 {
				require.NotNil(t, apiErr)
				assert.False(t, types.IsSkipRetryError(apiErr))
				assert.Empty(t, gotPath)
				return
			}
			assert.Equal(t, tc.path, gotPath)
			assert.Equal(t, tc.body, string(gotBody))
			assert.Equal(t, tc.settled, settlement.settled)
			assert.Equal(t, tc.refunded, settlement.refunded)
			if tc.status != http.StatusOK {
				require.NotNil(t, apiErr)
				assert.Equal(t, tc.status, apiErr.StatusCode)
				return
			}
			require.Nil(t, apiErr)
			assert.Equal(t, tc.status, recorder.Code)
			assert.Equal(t, tc.response, recorder.Body.String())
		})
	}
}

// OCR and ASR take only a multipart upload, and TTS needs text within the
// largest billable character count; each is rejected before any upstream call.
func TestDeepSeekToolsRequestValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, path, contentType, body, err string
	}{
		{"ocr without an upload", "/v1/tools/ocr", "application/json", `{"file":"report.pdf"}`, "multipart/form-data body required"},
		{"asr without an upload", "/v1/tools/asr", "application/json", `{}`, "multipart/form-data body required"},
		{"tts without text", "/v1/tools/tts", "application/json", `{"text":"  "}`, "text is required"},
		{"tts text that is not a string", "/v1/tools/tts", "application/json", `{"text":42}`, "text must be a string"},
		{"tts beyond the billable characters", "/v1/tools/tts", "application/json", `{"text":"` + strings.Repeat("字", 500_001) + `"}`, "more than 1000000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
			c.Request.Header.Set("Content-Type", tc.contentType)
			_, err := helper.GetAndValidateRequest(c, types.RelayFormatDeepSeekTools)
			require.ErrorContains(t, err, tc.err)
		})
	}
	assert.Equal(t, 13, helper.DeepSeekTTSBillingChars("你好，DeepSeek"))
}
