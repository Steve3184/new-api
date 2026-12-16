package router

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/plugins"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestListModelsSupportsOpenAIAndGeminiAuthentication(t *testing.T) {
	setupRelayRouterTestDB(t)

	user := model.User{
		Username: "models-user",
		Status:   common.UserStatusEnabled,
		Group:    "default",
		Quota:    100,
	}
	require.NoError(t, model.DB.Create(&user).Error)
	require.NoError(t, model.DB.Create(&model.Token{
		UserId:         user.Id,
		Key:            "modelstestkey",
		Status:         common.TokenStatusEnabled,
		ExpiredTime:    -1,
		UnlimitedQuota: true,
	}).Error)

	engine := gin.New()
	SetRelayRouter(engine)

	tests := []struct {
		name           string
		path           string
		headerName     string
		expectedObject string
		expectedField  string
	}{
		{
			name:           "OpenAI bearer token",
			path:           "/v1/models",
			headerName:     "Authorization",
			expectedObject: "list",
			expectedField:  "data",
		},
		{
			name:          "Gemini API key header",
			path:          "/v1/models",
			headerName:    "x-goog-api-key",
			expectedField: "models",
		},
		{
			name:          "Gemini API key query",
			path:          "/v1/models?key=modelstestkey",
			expectedField: "models",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, test.path, nil)
			if test.headerName != "" {
				value := "modelstestkey"
				if test.headerName == "Authorization" {
					value = "Bearer " + value
				}
				request.Header.Set(test.headerName, value)
			}

			engine.ServeHTTP(recorder, request)

			require.Equal(t, http.StatusOK, recorder.Code)
			var payload map[string]any
			require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &payload))
			assert.Contains(t, payload, test.expectedField)
			assert.NotContains(t, payload, "error")
			if test.expectedObject != "" {
				assert.Equal(t, test.expectedObject, payload["object"])
			}
		})
	}
}

func TestGeminiRelayHandsLongRunningPredictionToPluginRoute(t *testing.T) {
	setupRelayRouterTestDB(t)
	require.NoError(t, i18n.Init())
	user := model.User{Username: "veo-user", Status: common.UserStatusEnabled, Group: "default", Quota: 100}
	require.NoError(t, model.DB.Create(&user).Error)
	require.NoError(t, model.DB.Create(&model.Token{UserId: user.Id, Key: "veotestkey", Status: common.TokenStatusEnabled, ExpiredTime: -1, UnlimitedQuota: true}).Error)

	engine := gin.New()
	SetRelayRouter(engine)
	source, err := plugins.Source("google")
	require.NoError(t, err)
	registry := jsplugin.NewRegistry()
	_, err = registry.RegisterFactory(source, jsplugin.Options{Key: "google"})
	require.NoError(t, err)
	// The plugin route authenticates as in production, then names itself.
	handlers := func(generation *jsplugin.RoutingGeneration, group jsplugin.RouteGroup) []gin.HandlerFunc {
		production := productionPluginRouteHandlers(generation, group)
		return []gin.HandlerFunc{production[0], production[1], production[2], func(c *gin.Context) {
			c.String(http.StatusOK, "plugin %s for user %d", group.Bindings[0].Plugin.Meta.Key, c.GetInt("id"))
		}}
	}
	require.NoError(t, registry.SetGenerationPreparer(newPluginGenerationBuilder(engine.Routes(), nil, handlers).prepare))
	require.Empty(t, registry.RoutingErrors())
	previousRegistry := defaultPluginDispatcher.registry
	defaultPluginDispatcher.registry = registry
	t.Cleanup(func() { defaultPluginDispatcher.registry = previousRegistry })
	engine.NoRoute(defaultPluginDispatcher.dispatch)

	for _, testCase := range []struct {
		method   string
		path     string
		toPlugin bool
	}{
		{method: http.MethodPost, path: "/v1beta/models/veo-3.1-generate-preview:predictLongRunning", toPlugin: true},
		{method: http.MethodGet, path: "/v1beta/models/veo-3.1-generate-preview/operations/task_sample", toPlugin: true},
		{method: http.MethodPost, path: "/v1beta/models/gemini-2.5-flash:generateContent"},
	} {
		t.Run(testCase.path, func(t *testing.T) {
			request := httptest.NewRequest(testCase.method, testCase.path, strings.NewReader(`{}`))
			request.Header.Set("x-goog-api-key", "veotestkey")
			recorder := httptest.NewRecorder()
			engine.ServeHTTP(recorder, request)

			if testCase.toPlugin {
				assert.Equal(t, fmt.Sprintf("plugin google for user %d", user.Id), recorder.Body.String())
				return
			}
			// The relay looks for a Gemini channel serving the model; there is none.
			assert.Equal(t, http.StatusNotFound, recorder.Code)
			assert.Contains(t, recorder.Body.String(), `"code":"model_not_found"`)
		})
	}
}

func setupRelayRouterTestDB(t *testing.T) {
	t.Helper()

	gin.SetMode(gin.TestMode)
	originalIsMasterNode := common.IsMasterNode
	originalRedisEnabled := common.RedisEnabled
	originalSQLitePath := common.SQLitePath
	originalMainDatabaseType := common.MainDatabaseType()
	originalLogDatabaseType := common.LogDatabaseType()
	originalSQLDSN, hadSQLDSN := os.LookupEnv("SQL_DSN")

	common.IsMasterNode = false
	common.RedisEnabled = false
	common.SQLitePath = fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	require.NoError(t, os.Setenv("SQL_DSN", "local"))
	require.NoError(t, model.InitDB())
	model.LOG_DB = model.DB
	// Channel selection reads the channel table, for group reference channels too.
	require.NoError(t, model.DB.AutoMigrate(&model.User{}, &model.Token{}, &model.Channel{}, &model.Ability{}, &model.SubscriptionPlan{}))

	t.Cleanup(func() {
		if sqlDB, err := model.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
		common.IsMasterNode = originalIsMasterNode
		common.RedisEnabled = originalRedisEnabled
		common.SQLitePath = originalSQLitePath
		common.SetDatabaseTypes(originalMainDatabaseType, originalLogDatabaseType)
		if hadSQLDSN {
			require.NoError(t, os.Setenv("SQL_DSN", originalSQLDSN))
		} else {
			require.NoError(t, os.Unsetenv("SQL_DSN"))
		}
	})
}

func TestNvidiaNIMRelay(t *testing.T) {
	h := newRelayHarness(t, SetVideoRouter)
	before := ratio_setting.ModelPrice2JSONString()
	t.Cleanup(func() { require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(before)) })
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"gpt-4o-mini":0.002}`))
	const native = `{"model":"gpt-4o-mini","task":{},"schema":{},"context":{"id":9007199254740993,"active":false},"predict":{},"output":{}}`
	for _, tc := range []struct {
		model, path, fields, upstream, reply, output string
	}{
		{"nvidia/kumo-tabular", "predictions", "", "/v1/structured-data/nvidia/kumo-tabular/predictions", `{"predictions":[{"prediction":false}]}`, `"prediction":false`},
		{"perplexity-ai/pplx-decider-v1.3", "systemone", `"state":"blue","questions":{"q":{"type":"noul","instructions":"Is blue a color?"}}`, "/v1/decisions", `{"answers":{"q":{"noul":1}},"usage":{"input_tokens":5,"output_tokens":1}}`, `"noul":1`},
		{"nvidia/nemoguard-jailbreak-detect", "moderations", `"input":"hello"`, "/v1/security/nvidia/nemoguard-jailbreak-detect", `{"jailbreak":false,"score":-0.7}`, `"flagged":false`},
		{"nvidia/nemotron-ocr-v1", "ocr", `"input":[{"type":"image_url","url":"data:image/png;base64,YQ=="}]`, "/v1/cv/nvidia/nemotron-ocr-v1", `{"data":[]}`, `"data":[]`},
		{"nvidia/nemotron-page-elements-v3", "layout", `"input":[{"type":"image_url","url":"data:image/png;base64,abc"}]`, "/v1/cv/nvidia/nemotron-page-elements-v3", `{"data":[{"bounding_boxes":{}}]}`, `"bounding_boxes"`},
		{"nvidia/cuopt", "cuopt", `"action":"cuOpt_OptimizedRouting","data":{}`, "/v1/nvidia/cuopt", `{"response":{"solver_response":{"status":0}}}`, `"status":0`},
		{"nvidia/nemotron-3.5-parse", "parse", "", "/v1/retrieval/nvidia/nemotron-3.5-parse/parse", `{"content":"hello","usage":{"output_tokens":1}}`, `"content":"hello"`},
		{"nvidia/nemotron-3.5-rerank-8b", "rerank", `"query":"color","documents":["a","b"],"top_n":1,"return_documents":true`, "/v1/retrieval/nvidia/nemotron-3.5-rerank-8b/reranking", `{"rankings":[{"index":1,"logit":0},{"index":0,"logit":-2}]}`, `"relevance_score":0.5`},
		{"nvidia/nemotron-3.5-embed-1b", "embeddings", `"input":["a"],"input_type":"passage"`, "/v1/embeddings", `{"data":[{"embedding":[0.5]}]}`, `"embedding":[0.5]`},
		{"black-forest-labs/flux-3-image-klein", "images/generations", `"prompt":"cup","steps":2,"size":"512x512"`, "/v1/genai/black-forest-labs/flux-3-image-klein", `{"artifacts":[{"finishReason":"SUCCESS","base64":"YQ=="}]}`, `"b64_json":"YQ=="`},
		{"microsoft/trellis", "3d", `"prompt":"a cup","seed":0`, "/v1/genai/microsoft/trellis", `{"artifacts":[{"base64":"YQ==","finishReason":"SUCCESS"}]}`, `"artifacts"`},
		{"fastino/gliner2-pii", "chat/completions", `"messages":[{"role":"user","content":"abc"}],"labels":["email"],"threshold":0`, "/v1/chat/completions", chatReply, `"choices"`},
	} {
		t.Run(tc.path, func(t *testing.T) {
			ch := h.newChannel(constant.ChannelTypeNvidiaNIM, "nim-test")
			mapping := fmt.Sprintf(`{"gpt-4o-mini":"%s"}`, tc.model)
			ch.ModelMapping = &mapping
			h.install(t, ch)
			h.upstream.reset()
			h.upstream.respond = func(w http.ResponseWriter, _ int, _ capturedRequest) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, tc.reply)
			}
			input := native
			typ := "application/json"
			if tc.fields != "" {
				input = `{"model":"gpt-4o-mini",` + tc.fields + "}"
			}
			if tc.path == "parse" {
				var b bytes.Buffer
				form := multipart.NewWriter(&b)
				require.NoError(t, form.WriteField("model", relayTestModel))
				require.NoError(t, form.WriteField("options", `{"decoding":{"max_output_tokens":128}}`))
				file, err := form.CreateFormFile("document", "demo.png")
				require.NoError(t, err)
				_, err = io.WriteString(file, "\x89PNG\r\n\x1a\n")
				require.NoError(t, err)
				require.NoError(t, form.Close())
				input, typ = b.String(), form.FormDataContentType()
			}
			outcome := h.send(t, "/v1/"+tc.path, typ, input)
			require.Equal(t, 200, outcome.status, outcome.body)
			assert.Contains(t, outcome.body, tc.output)
			calls := h.upstream.captured()
			require.Len(t, calls, 1)
			call := calls[0]
			assert.Equal(t, "Bearer nim-test", call.Header.Get("Authorization"))
			assert.Equal(t, "application/json", call.Header.Get("Accept"))
			assert.Equal(t, tc.upstream, call.URL)
			switch tc.path {
			case "predictions":
				assert.Greater(t, outcome.quota, 0)
				assert.Contains(t, call.Body, `"id":9007199254740993`)
				assert.Contains(t, call.Body, `"active":false`)
				assert.Equal(t, "kumo-tabular", gjson.Get(call.Body, "model").String())
				h.upstream.respond = func(w http.ResponseWriter, _ int, _ capturedRequest) { _, _ = io.WriteString(w, `{"error":"failed"}`) }
				rejected := h.post(t, "/v1/predictions", input)
				assert.Equal(t, 502, rejected.status, rejected.body)
				assert.Zero(t, rejected.quota)
				h.upstream.reset()
				rejected = h.post(t, "/v1/predictions", `{"model":"gpt-4o-mini","task":false}`)
				assert.Equal(t, 400, rejected.status)
				assert.Empty(t, h.upstream.captured())
				assert.Zero(t, rejected.quota)
			case "cuopt", "layout", "ocr", "3d":
				assert.False(t, gjson.Get(call.Body, "model").Exists())
			case "parse":
				assert.Contains(t, call.Body, "image/png")
				assert.Contains(t, call.Body, `"max_output_tokens":128`)
				assert.NotContains(t, call.Body, `name="model"`)
			case "moderations":
				assert.JSONEq(t, `{"input":"hello"}`, call.Body)
			case "embeddings":
				assert.Equal(t, "passage", gjson.Get(call.Body, "input_type").String())
			case "images/generations":
				assert.JSONEq(t, `{"prompt":"cup","steps":2,"width":512,"height":512}`, call.Body)
			case "chat/completions":
				assert.Contains(t, call.Body, `"threshold":0`)
			}
		})
	}
	t.Run("streamed chat keeps the usage request", func(t *testing.T) {
		ch := h.newChannel(constant.ChannelTypeNvidiaNIM, "nim-test")
		ch.ModelMapping = common.GetPointer(`{"gpt-4o-mini":"z-ai/glm-5.3-flash"}`)
		h.install(t, ch)
		h.upstream.reset()
		h.upstream.respond = func(w http.ResponseWriter, _ int, request capturedRequest) { writeChat(w, request) }
		body := strings.Replace(relayTestBody, `"max_tokens"`, `"stream":true,"stream_options":{"include_usage":true},"max_tokens"`, 1)
		outcome := h.post(t, "/v1/chat/completions", body)
		require.Equal(t, 200, outcome.status, outcome.body)
		calls := h.upstream.captured()
		require.Len(t, calls, 1)
		assert.True(t, gjson.Get(calls[0].Body, "stream_options.include_usage").Bool(), calls[0].Body)
	})
	t.Run("ratio priced prediction bills the request estimate", func(t *testing.T) {
		countToken, prices, ratios := constant.CountToken, ratio_setting.ModelPrice2JSONString(), ratio_setting.ModelRatio2JSONString()
		t.Cleanup(func() {
			constant.CountToken = countToken
			require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(prices))
			require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(ratios))
		})
		constant.CountToken = true
		require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{}`))
		require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(`{"gpt-4o-mini":1}`))
		ch := h.newChannel(constant.ChannelTypeNvidiaNIM, "nim-test")
		ch.ModelMapping = common.GetPointer(`{"gpt-4o-mini":"nvidia/kumo-tabular"}`)
		h.install(t, ch)
		h.upstream.respond = func(w http.ResponseWriter, _ int, _ capturedRequest) {
			_, _ = io.WriteString(w, `{"predictions":[{"prediction":false}]}`)
		}
		outcome := h.post(t, "/v1/predictions", native)
		require.Equal(t, 200, outcome.status, outcome.body)
		assert.Positive(t, outcome.log.PromptTokens)
		assert.Positive(t, outcome.quota)
	})
	h.upstream.reset()
	for _, kind := range []int{constant.ChannelTypeOpenAI, constant.ChannelTypeNvidiaNIM} {
		h.install(t, h.newChannel(kind, "test"))
		assert.NotEqual(t, 200, h.post(t, "/v1/predictions", native).status)
	}
	assert.Empty(t, h.upstream.captured())
}
