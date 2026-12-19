package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type inFlightSample struct {
	token    int
	channelA int
	channelB int
}

// The channel and API key tables show the requests in progress. A request
// counts against its API key and the channel of its current attempt, a retry
// moves the channel count, and every count is returned however it ends.
func TestInFlightCountsFollowRequestLifecycle(t *testing.T) {
	require.NoError(t, i18n.Init())
	gin.SetMode(gin.TestMode)
	setupDashboardAuthMiddlewareTest(t)
	require.NoError(t, model.DB.AutoMigrate(&model.Token{}, &model.SubscriptionPlan{}))
	t.Setenv("LOG_SQL_DSN", "")
	require.NoError(t, model.InitLogDB())
	user := createMiddlewarePATUser(t, "in-flight-owner", "in-flight-owner-pat")
	key := "inflightownerkey0123456789abcdefghijklmnopqrstuv"
	token := &model.Token{
		UserId: user.Id, Key: key, Name: "in-flight key", Status: common.TokenStatusEnabled,
		ExpiredTime: -1, UnlimitedQuota: true,
	}
	require.NoError(t, model.DB.Create(token).Error)
	channelA := &model.Channel{Id: 9101, Name: "in-flight A", Key: "sk-a", Status: common.ChannelStatusEnabled}
	channelB := &model.Channel{Id: 9102, Name: "in-flight B", Key: "sk-b", Status: common.ChannelStatusEnabled}
	sample := func() inFlightSample {
		channels := service.ChannelInFlightCounts([]int{channelA.Id, channelB.Id})
		return inFlightSample{
			token:    service.TokenInFlightCounts([]int{token.Id})[token.Id],
			channelA: channels[channelA.Id],
			channelB: channels[channelB.Id],
		}
	}

	var during inFlightSample
	handler := func(c *gin.Context) {
		require.Nil(t, SetupContextForSelectedChannel(c, channelA, "gpt-in-flight"))
		if c.Query("end") == "retry" {
			require.Nil(t, SetupContextForSelectedChannel(c, channelB, "gpt-in-flight"))
		}
		during = sample()
		switch c.Query("end") {
		case "error":
			c.JSON(http.StatusBadGateway, gin.H{"error": "upstream failed"})
		case "panic":
			panic("adaptor crashed")
		case "abort":
			// The client went away: the relay stops without a response.
			<-c.Request.Context().Done()
		default:
			c.Status(http.StatusOK)
		}
	}
	router := gin.New()
	router.Use(gin.CustomRecovery(func(c *gin.Context, _ any) { c.AbortWithStatus(http.StatusInternalServerError) }))
	router.POST("/v1/chat/completions", TokenAuth(), handler)
	// Channel tests set up a channel on a request no owner tracks.
	router.POST("/untracked", handler)

	cases := []struct {
		name       string
		path       string
		wantStatus int
		wantDuring inFlightSample
	}{
		{name: "success", path: "/v1/chat/completions?end=ok", wantStatus: http.StatusOK, wantDuring: inFlightSample{token: 1, channelA: 1}},
		{name: "retry moves the channel count", path: "/v1/chat/completions?end=retry", wantStatus: http.StatusOK, wantDuring: inFlightSample{token: 1, channelB: 1}},
		{name: "upstream error", path: "/v1/chat/completions?end=error", wantStatus: http.StatusBadGateway, wantDuring: inFlightSample{token: 1, channelA: 1}},
		{name: "panic", path: "/v1/chat/completions?end=panic", wantStatus: http.StatusInternalServerError, wantDuring: inFlightSample{token: 1, channelA: 1}},
		{name: "client abort", path: "/v1/chat/completions?end=abort", wantStatus: http.StatusOK, wantDuring: inFlightSample{token: 1, channelA: 1}},
		{name: "untracked request", path: "/untracked?end=ok", wantStatus: http.StatusOK, wantDuring: inFlightSample{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			if tc.name == "client abort" {
				cancel()
			}
			defer cancel()
			req := httptest.NewRequest(http.MethodPost, tc.path, nil).WithContext(ctx)
			req.Header.Set("Authorization", "Bearer sk-"+key)
			response := httptest.NewRecorder()
			during = inFlightSample{}

			router.ServeHTTP(response, req)

			assert.Equal(t, tc.wantStatus, response.Code)
			assert.Equal(t, tc.wantDuring, during)
			assert.Equal(t, inFlightSample{}, sample())
		})
	}
}

// With Redis, each node publishes its counts and a read adds the latest
// counts of the other nodes to its own live ones until a node's snapshot
// expires.
func TestInFlightCountsAddOtherNodes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	redisServer, _ := useRateLimitMiniRedis(t)
	previousNodeName := common.NodeName
	common.NodeName = "node-a"
	t.Cleanup(func() { common.NodeName = previousNodeName })

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	end := service.TrackInFlight(c, 9301)
	service.HoldInFlightChannel(c, 9201)
	require.NoError(t, service.PublishInFlightCounts())
	assert.Equal(t, "1", redisServer.HGet("in_flight:node:node-a", "c9201"))
	assert.Equal(t, "1", redisServer.HGet("in_flight:node:node-a", "t9301"))

	_, err := redisServer.ZAdd("in_flight:nodes", float64(time.Now().Unix()), "node-b")
	require.NoError(t, err)
	redisServer.HSet("in_flight:node:node-b", "c9201", "2", "t9301", "1")
	redisServer.SetTTL("in_flight:node:node-b", 10*time.Second)

	assert.Equal(t, map[int]int{9201: 3, 9202: 0}, service.ChannelInFlightCounts([]int{9201, 9202}))
	assert.Equal(t, map[int]int{9301: 2}, service.TokenInFlightCounts([]int{9301}))

	end()
	require.NoError(t, service.PublishInFlightCounts())
	assert.False(t, redisServer.Exists("in_flight:node:node-a"))
	assert.Equal(t, map[int]int{9201: 2}, service.ChannelInFlightCounts([]int{9201}))

	redisServer.FastForward(11 * time.Second)
	assert.Equal(t, map[int]int{9201: 0}, service.ChannelInFlightCounts([]int{9201}))
}
