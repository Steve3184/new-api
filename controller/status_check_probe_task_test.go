package controller

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	lmfpd "github.com/Ikaleio/dubias/sdk/go"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	perfmetrics "github.com/QuantumNous/new-api/pkg/perf_metrics"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/perf_metrics_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunStatusCheckProbeTaskRecordsOneProbeAndHonorsBackoff(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.StatusCheckProbeState{}))

	previousGroups := common.StatusCheckGroups
	previousFlexibleMode := common.StatusCheckFlexibleMode
	previousProbeTest := runStatusCheckProbeChannelTest
	common.StatusCheckGroups = `["default"]`
	common.StatusCheckFlexibleMode = `{"groups":{"default":{"enabled":true,"idle_minutes":1,"max_consecutive_probes":1}}}`
	runStatusCheckProbeChannelTest = func(context.Context, *model.Channel, int, string, string, bool) testResult {
		return testResult{}
	}
	t.Cleanup(func() {
		common.StatusCheckGroups = previousGroups
		common.StatusCheckFlexibleMode = previousFlexibleMode
		runStatusCheckProbeChannelTest = previousProbeTest
	})

	rootUser := &model.User{
		Username: "status-probe-root",
		Password: "unused",
		Role:     common.RoleRootUser,
		Status:   common.UserStatusEnabled,
		Group:    "default",
	}
	require.NoError(t, db.Create(rootUser).Error)
	channel := &model.Channel{
		Name:   "status-probe-channel",
		Key:    "status-probe-key",
		Group:  "default",
		Status: common.ChannelStatusEnabled,
	}
	require.NoError(t, db.Create(channel).Error)
	require.NoError(t, db.Create(&model.StatusCheckProbeState{
		Group:       "default",
		LastProbeAt: time.Now().Add(-2 * time.Minute).Unix(),
	}).Error)

	summary, err := runStatusCheckProbeTask(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, summary.Tested)
	assert.Equal(t, 1, summary.Succeeded)

	var state model.StatusCheckProbeState
	require.NoError(t, db.First(&state, "`group` = ?", "default").Error)
	assert.Equal(t, 1, state.ConsecutiveProbeCount)

	state.LastProbeAt = time.Now().Add(-2 * time.Minute).Unix()
	require.NoError(t, db.Save(&state).Error)
	summary, err = runStatusCheckProbeTask(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, summary.SkippedBackoff)
	assert.Zero(t, summary.Tested)
}

func TestRunStatusCheckProbeTaskContinuousModeIgnoresProbeStreak(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.StatusCheckProbeState{}))

	previousGroups := common.StatusCheckGroups
	previousFlexibleMode := common.StatusCheckFlexibleMode
	previousProbeTest := runStatusCheckProbeChannelTest
	common.StatusCheckGroups = `["default"]`
	common.StatusCheckFlexibleMode = `{"groups":{"default":{"enabled":true,"idle_minutes":5,"max_consecutive_probes":0}}}`
	runStatusCheckProbeChannelTest = func(context.Context, *model.Channel, int, string, string, bool) testResult {
		return testResult{}
	}
	t.Cleanup(func() {
		common.StatusCheckGroups = previousGroups
		common.StatusCheckFlexibleMode = previousFlexibleMode
		runStatusCheckProbeChannelTest = previousProbeTest
	})

	require.NoError(t, db.Create(&model.User{
		Username: "status-probe-continuous-root",
		Password: "unused",
		Role:     common.RoleRootUser,
		Status:   common.UserStatusEnabled,
		Group:    "default",
	}).Error)
	require.NoError(t, db.Create(&model.Channel{
		Name:   "status-probe-continuous-channel",
		Key:    "status-probe-continuous-key",
		Group:  "default",
		Status: common.ChannelStatusEnabled,
	}).Error)
	now := time.Now()
	require.NoError(t, db.Create(&model.StatusCheckProbeState{
		Group:                 "default",
		LastProbeAt:           now.Add(-6 * time.Minute).Unix(),
		ConsecutiveProbeCount: 5000,
	}).Error)

	summary, err := runStatusCheckProbeTask(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, summary.Tested)
	assert.Zero(t, summary.SkippedBackoff)

	// Real traffic inside the idle window still suppresses the probe.
	require.NoError(t, model.TouchStatusCheckProbePassiveActivity("default", now.Unix()))
	summary, err = runStatusCheckProbeTask(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, summary.SkippedRecent)
	assert.Zero(t, summary.Tested)
}

func TestStatusCheckFlexibleProbeGroupsUsesPerGroupSettings(t *testing.T) {
	previousGroups := common.StatusCheckGroups
	previousFlexibleMode := common.StatusCheckFlexibleMode
	t.Cleanup(func() {
		common.StatusCheckGroups = previousGroups
		common.StatusCheckFlexibleMode = previousFlexibleMode
	})

	common.StatusCheckGroups = `["default"]`
	common.StatusCheckFlexibleMode = `{"groups":{"default":{"enabled":false,"idle_minutes":5,"max_consecutive_probes":3}}}`
	assert.Empty(t, statusCheckFlexibleProbeGroups())

	common.StatusCheckFlexibleMode = `{"groups":{"default":{"enabled":true,"idle_minutes":5,"max_consecutive_probes":3}}}`
	groups := statusCheckFlexibleProbeGroups()
	require.Len(t, groups, 1)
	assert.Equal(t, "default", groups[0].Group)
	assert.Equal(t, 5, groups[0].Config.IdleMinutes)
	assert.Equal(t, 3, groups[0].Config.MaxConsecutiveProbes)
}

func TestRunStatusCheckDegradationTaskJudgesAnswersAndHonorsInterval(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.StatusCheckDegradationResult{}))

	previousGroups := common.StatusCheckGroups
	previousDegradationMode := common.StatusCheckDegradationMode
	previousMemoryCache := common.MemoryCacheEnabled
	previousChannelTest := runStatusCheckDegradationChannelTest
	common.StatusCheckGroups = `["default"]`
	common.StatusCheckDegradationMode = `{"groups":{"default":{"enabled":true,"interval_minutes":30,"models":[{"model":"good-model","effort":"high"},{"model":"bad-model","effort":""},{"model":"missing-model","effort":"low"}]}}}`
	common.MemoryCacheEnabled = false
	// Checks run at once, so the stub is called from several goroutines.
	var sentEffortsMu sync.Mutex
	var sentEfforts []string
	runStatusCheckDegradationChannelTest = func(_ context.Context, _ *model.Channel, _ int, testModel string, _ string, isStream bool, _ int, request dto.Request) testResult {
		chatRequest, ok := request.(*dto.GeneralOpenAIRequest)
		if !assert.True(t, ok) || !assert.NotNil(t, chatRequest.Stream) {
			return testResult{}
		}
		assert.True(t, isStream)
		assert.True(t, *chatRequest.Stream)
		sentEffortsMu.Lock()
		sentEfforts = append(sentEfforts, chatRequest.ReasoningEffort)
		sentEffortsMu.Unlock()
		if testModel == "good-model" {
			return testResult{responseBody: []byte(`{"object":"chat.completion","choices":[{"message":{"role":"assistant","content":"21"}}]}`)}
		}
		return testResult{responseBody: []byte("data: {\"choices\":[{\"delta\":{\"content\":\"2\"}}]}\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"9\"}}]}\n\ndata: [DONE]\n")}
	}
	t.Cleanup(func() {
		common.StatusCheckGroups = previousGroups
		common.StatusCheckDegradationMode = previousDegradationMode
		common.MemoryCacheEnabled = previousMemoryCache
		runStatusCheckDegradationChannelTest = previousChannelTest
	})

	require.NoError(t, db.Create(&model.User{
		Username: "status-degradation-root",
		Password: "unused",
		Role:     common.RoleRootUser,
		Status:   common.UserStatusEnabled,
		Group:    "default",
	}).Error)
	channel := &model.Channel{
		Name:   "status-degradation-channel",
		Key:    "status-degradation-key",
		Group:  "default",
		Models: "good-model,bad-model",
		Status: common.ChannelStatusEnabled,
	}
	require.NoError(t, db.Create(channel).Error)
	for _, modelName := range []string{"good-model", "bad-model"} {
		require.NoError(t, db.Create(&model.Ability{Group: "default", Model: modelName, ChannelId: channel.Id, Enabled: true}).Error)
	}

	summary, err := runStatusCheckDegradationTask(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, summary.Passed)
	assert.Equal(t, 1, summary.Degraded)
	assert.Equal(t, 1, summary.SkippedNoChannel)
	assert.ElementsMatch(t, []string{"high", ""}, sentEfforts)

	var results []model.StatusCheckDegradationResult
	require.NoError(t, db.Find(&results).Error)
	require.Len(t, results, 3)
	resultByModel := lo.KeyBy(results, func(result model.StatusCheckDegradationResult) string {
		return result.Model
	})
	assert.Equal(t, model.StatusCheckDegradationPassed, resultByModel["good-model"].Status)
	assert.Equal(t, "21", resultByModel["good-model"].Answer)
	assert.Equal(t, model.StatusCheckDegradationDegraded, resultByModel["bad-model"].Status)
	assert.Equal(t, "29", resultByModel["bad-model"].Answer)
	assert.Equal(t, model.StatusCheckDegradationError, resultByModel["missing-model"].Status)

	summary, err = runStatusCheckDegradationTask(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 3, summary.SkippedRecent)
	assert.Len(t, sentEfforts, 2)
}

func TestScheduledAutoCheckRunsTheAstraTestAndKeepsItsOwnHistory(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.StatusCheckDegradationResult{}))
	previousGroups := common.StatusCheckGroups
	previousDegradationMode := common.StatusCheckDegradationMode
	previousMemoryCache := common.MemoryCacheEnabled
	previousChannelTest := runStatusCheckDegradationChannelTest
	common.StatusCheckGroups = `["default"]`
	common.StatusCheckDegradationMode = `{"groups":{"default":{"enabled":true,"interval_minutes":30,"models":[{"model":"gpt-6.3-astra","method":"auto"}]}}}`
	common.MemoryCacheEnabled = false
	calls := 0
	runStatusCheckDegradationChannelTest = func(_ context.Context, _ *model.Channel, _ int, _ string, _ string, _ bool, _ int, request dto.Request) testResult {
		calls++
		responses, ok := request.(*dto.OpenAIResponsesRequest)
		require.True(t, ok)
		require.NotNil(t, responses.Reasoning)
		assert.Equal(t, "disabled", responses.Reasoning.Effort)
		return testResult{localErr: errors.New("Unsupported value: 'disabled' is not supported with the 'gpt-6.3-astra' model.")}
	}
	t.Cleanup(func() {
		common.StatusCheckGroups = previousGroups
		common.StatusCheckDegradationMode = previousDegradationMode
		common.MemoryCacheEnabled = previousMemoryCache
		runStatusCheckDegradationChannelTest = previousChannelTest
	})
	require.NoError(t, db.Create(&model.User{Username: "status-auto-root", Password: "unused", Role: common.RoleRootUser, Status: common.UserStatusEnabled, Group: "default"}).Error)
	channel := &model.Channel{Name: "status-auto-channel", Key: "status-auto-key", Group: "default", Models: "gpt-6.3-astra", Status: common.ChannelStatusEnabled}
	require.NoError(t, db.Create(channel).Error)
	require.NoError(t, db.Create(&model.Ability{Group: "default", Model: "gpt-6.3-astra", ChannelId: channel.Id, Enabled: true}).Error)

	summary, err := runStatusCheckDegradationTask(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, summary.Degraded)
	var results []model.StatusCheckDegradationResult
	require.NoError(t, db.Find(&results).Error)
	require.Len(t, results, 1)
	assert.Equal(t, "auto", results[0].Method)
	assert.Equal(t, "disabled", results[0].Answer)

	summary, err = runStatusCheckDegradationTask(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, summary.SkippedRecent)
	assert.Equal(t, 1, calls)
	page := perfmetrics.StatusResult{Groups: []perfmetrics.StatusGroup{{Group: "default"}}}
	require.NoError(t, perfmetrics.AttachStatusCheckDegradation(&page, 24))
	require.Len(t, page.Groups[0].Degradation, 1)
	assert.Equal(t, "auto", page.Groups[0].Degradation[0].Method)
	assert.Equal(t, 1, page.Groups[0].Degradation[0].JudgedCount)
}

func TestDegradationMethodsKeepIndependentHistoryAndIntervals(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.StatusCheckDegradationResult{}))
	previous := common.StatusCheckDegradationMode
	t.Cleanup(func() { common.StatusCheckDegradationMode = previous })
	common.StatusCheckDegradationMode = `{"groups":{"vip":{"enabled":true,"models":[
		{"model":"gpt-6.3-astra","method":"candy"},
		{"model":"gpt-6.3-astra"},
		{"model":"gpt-6.3-astra","method":"fingerprint"}
	]}}}`
	now := time.Now().Unix()
	for _, row := range []model.StatusCheckDegradationResult{
		{Group: "vip", Model: "gpt-6.3-astra", CheckedAt: now - 5, Status: "passed", Answer: "21"},
		{Group: "vip", Model: "gpt-6.3-astra", Method: "astra", CheckedAt: now, Status: "degraded"},
	} {
		require.NoError(t, model.CreateStatusCheckDegradationResult(&row))
	}
	last, err := model.GetStatusCheckDegradationLastCheckedAt([]string{"vip"})
	require.NoError(t, err)
	assert.Equal(t, map[model.StatusCheckDegradationKey]int64{
		{Group: "vip", Model: "gpt-6.3-astra", Method: "candy"}: now - 5,
		{Group: "vip", Model: "gpt-6.3-astra", Method: "astra"}: now,
	}, last)
	page := perfmetrics.StatusResult{Groups: []perfmetrics.StatusGroup{{Group: "vip"}}}
	require.NoError(t, perfmetrics.AttachStatusCheckDegradation(&page, 24))
	rows := page.Groups[0].Degradation
	require.Len(t, rows, 3)
	assert.Equal(t, 100.0, rows[0].PassRate)
	assert.Equal(t, 1, rows[1].JudgedCount)
	assert.Zero(t, rows[1].PassRate)
	assert.Empty(t, rows[2].Checks)
}

func TestAttachStatusCheckDegradationSendsEmptyChecksForAnUncheckedModel(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.StatusCheckDegradationResult{}))

	previousDegradationMode := common.StatusCheckDegradationMode
	common.StatusCheckDegradationMode = `{"groups":{"default":{"enabled":true,"models":[{"model":"new-model","effort":""}]}}}`
	t.Cleanup(func() {
		common.StatusCheckDegradationMode = previousDegradationMode
	})

	result := perfmetrics.StatusResult{Groups: []perfmetrics.StatusGroup{{Group: "default"}}}
	require.NoError(t, perfmetrics.AttachStatusCheckDegradation(&result, 24))

	body, err := common.Marshal(result.Groups[0].Degradation)
	require.NoError(t, err)
	assert.JSONEq(t, `[{"model":"new-model","method":"candy","effort":"","pass_rate":0,"judged_count":0,"checks":[]}]`, string(body))
}

func TestJudgeStatusCheckCandyAnswer(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantStatus string
		wantAnswer string
	}{
		{name: "correct chat answer", body: `{"object":"chat.completion","choices":[{"message":{"content":"**21**"}}]}`, wantStatus: model.StatusCheckDegradationPassed, wantAnswer: "21"},
		{name: "inline thinking ignored", body: `{"object":"chat.completion","choices":[{"message":{"content":"<think>maybe 29</think>21"}}]}`, wantStatus: model.StatusCheckDegradationPassed, wantAnswer: "21"},
		{name: "responses output", body: `{"object":"response","output":[{"type":"reasoning"},{"type":"message","content":[{"type":"output_text","text":"29"}]}]}`, wantStatus: model.StatusCheckDegradationDegraded, wantAnswer: "29"},
		{name: "responses stream deltas", body: "data: {\"type\":\"response.output_text.delta\",\"delta\":\"2\"}\n\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"1\"}\n", wantStatus: model.StatusCheckDegradationPassed, wantAnswer: "21"},
		{name: "non numeric answer", body: `{"object":"chat.completion","choices":[{"message":{"content":"无法确定"}}]}`, wantStatus: model.StatusCheckDegradationDegraded, wantAnswer: "无法确定"},
		{name: "empty answer", body: `{"object":"chat.completion","choices":[{"message":{"content":""}}]}`, wantStatus: model.StatusCheckDegradationError, wantAnswer: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, answer := judgeStatusCheckCandyAnswer(parseDegradationResponse([]byte(tt.body)).text)
			assert.Equal(t, tt.wantStatus, status)
			assert.Equal(t, tt.wantAnswer, answer)
		})
	}
}

func TestQueryStatusFillsIdleHoursWithDegradationChecks(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.PerfMetric{}))

	currentHour := time.Now().Unix() - time.Now().Unix()%3600
	busyHour := currentHour - 2*3600
	idleHour := currentHour - 3600
	require.NoError(t, db.Create(&[]model.PerfMetric{
		{ModelName: "gpt-5", Group: "status-fill", BucketTs: busyHour, RequestCount: 4, SuccessCount: 4, TotalLatencyMs: 4000, TtftSumMs: 800, TtftCount: 4, OutputTokens: 600, GenerationMs: 12000},
		{ModelName: perfmetrics.StatusCheckDegradationProbeModel, Group: "status-fill", BucketTs: busyHour, RequestCount: 1, SuccessCount: 0, TotalLatencyMs: 30000, TtftSumMs: 9000, TtftCount: 1},
		{ModelName: perfmetrics.StatusCheckDegradationProbeModel, Group: "status-fill", BucketTs: idleHour, RequestCount: 1, SuccessCount: 1, TotalLatencyMs: 20000, TtftSumMs: 1500, TtftCount: 1},
		{ModelName: "gpt-5", Group: "status-fill", BucketTs: currentHour - 100*3600, RequestCount: 10, SuccessCount: 5, TotalLatencyMs: 10000},
	}).Error)

	result, err := perfmetrics.QueryStatus(24, []string{"status-fill"}, nil)
	require.NoError(t, err)
	require.Len(t, result.Groups, 1)
	group := result.Groups[0]
	require.Len(t, group.History24, 24)
	assert.Equal(t, currentHour, group.History24[23].Ts)
	assert.Zero(t, group.History24[23].RequestCount)

	busy := group.History24[21]
	assert.Equal(t, busyHour, busy.Ts)
	assert.Equal(t, int64(4), busy.RequestCount)
	assert.Equal(t, 100.0, busy.Availability)
	assert.Equal(t, int64(200), busy.AvgTtftMs)
	assert.Equal(t, 50.0, busy.AvgTps)
	assert.False(t, busy.ProbeFilled)

	idle := group.History24[22]
	assert.Equal(t, idleHour, idle.Ts)
	assert.Equal(t, int64(1), idle.RequestCount)
	assert.Equal(t, int64(1500), idle.AvgTtftMs)
	assert.Zero(t, idle.AvgTps)
	assert.True(t, idle.ProbeFilled)

	assert.Equal(t, int64(5), group.RequestCount)
	assert.Equal(t, 100.0, group.Availability)

	require.Len(t, group.Beats, perfmetrics.StatusBeatCount)
	assert.Equal(t, currentHour, group.Beats[perfmetrics.StatusBeatCount-1].Ts)
	olderBeat := group.Beats[perfmetrics.StatusBeatCount-101]
	assert.Equal(t, currentHour-100*3600, olderBeat.Ts)
	assert.Equal(t, int64(10), olderBeat.RequestCount)
	assert.Equal(t, int64(5), olderBeat.SuccessCount)
	assert.Equal(t, 50.0, olderBeat.Availability)
	assert.True(t, group.Beats[perfmetrics.StatusBeatCount-2].ProbeFilled)
}

func TestQueryStatusUsesConfiguredBucketLength(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.PerfMetric{}))
	previousBucketTime := perf_metrics_setting.GetSetting().BucketTime
	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{"perf_metrics_setting.bucket_time": "5min"}))
	t.Cleanup(func() {
		require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{"perf_metrics_setting.bucket_time": previousBucketTime}))
	})

	const bucket = int64(300)
	currentBucket := time.Now().Unix() - time.Now().Unix()%bucket
	realBucket := currentBucket - bucket
	idleBucket := currentBucket - 2*bucket
	require.NoError(t, db.Create(&[]model.PerfMetric{
		{ModelName: "gpt-5", Group: "status-5min", BucketTs: realBucket, RequestCount: 4, SuccessCount: 1, TotalLatencyMs: 4000, CacheSampleCount: 4, CachedTokens: 50, InputTokens: 100},
		{ModelName: perfmetrics.StatusCheckProbeModel, Group: "status-5min", BucketTs: realBucket, RequestCount: 1, SuccessCount: 1, TotalLatencyMs: 100, InputTokens: 1000},
		{ModelName: perfmetrics.StatusCheckDegradationProbeModel, Group: "status-5min", BucketTs: idleBucket, RequestCount: 1, SuccessCount: 0, TotalLatencyMs: 9000},
	}).Error)

	result, err := perfmetrics.QueryStatus(24, []string{"status-5min"}, nil)
	require.NoError(t, err)
	assert.Equal(t, bucket, result.BucketSeconds)
	require.Len(t, result.Groups, 1)
	group := result.Groups[0]

	require.Len(t, group.History24, 24*12)
	assert.Equal(t, currentBucket, group.History24[len(group.History24)-1].Ts)
	assert.Equal(t, bucket, group.History24[1].Ts-group.History24[0].Ts)

	require.Len(t, group.Beats, perfmetrics.StatusBeatCount)
	last := len(group.Beats) - 1
	assert.Equal(t, currentBucket, group.Beats[last].Ts)
	realBeat := group.Beats[last-1]
	assert.Equal(t, realBucket, realBeat.Ts)
	assert.Equal(t, int64(5), realBeat.RequestCount)
	assert.Equal(t, int64(2), realBeat.SuccessCount)
	assert.False(t, realBeat.ProbeFilled)
	idleBeat := group.Beats[last-2]
	assert.Equal(t, idleBucket, idleBeat.Ts)
	assert.Equal(t, int64(1), idleBeat.RequestCount)
	assert.Zero(t, idleBeat.SuccessCount)
	assert.True(t, idleBeat.ProbeFilled)

	// Probe samples never contribute input tokens to the cache hit rate.
	assert.Equal(t, int64(100), group.CacheInputTokens)
	assert.Equal(t, 50.0, group.CacheHitRate)
}

func TestRunStatusCheckProbeTaskCountsOnlyTheFinalPriorityAttempt(t *testing.T) {
	tests := []struct {
		name       string
		group      string
		probeModel string
	}{
		{name: "channel test models", group: "vip"},
		{name: "configured model", group: "svip", probeModel: "probe-model"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := setupModelListControllerTestDB(t)
			require.NoError(t, db.AutoMigrate(&model.StatusCheckProbeState{}, &model.PerfMetric{}))

			previousGroups := common.StatusCheckGroups
			previousFlexibleMode := common.StatusCheckFlexibleMode
			previousMemoryCache := common.MemoryCacheEnabled
			previousRetryTimes := common.RetryTimes
			previousProbeTest := runStatusCheckProbeChannelTest
			common.StatusCheckGroups = `["` + tt.group + `"]`
			common.StatusCheckFlexibleMode = `{"groups":{"` + tt.group + `":{"enabled":true,"idle_minutes":1,"max_consecutive_probes":5,"model":"` + tt.probeModel + `"}}}`
			common.MemoryCacheEnabled = false
			common.RetryTimes = 3
			var testedChannels []string
			var testedModels []string
			runStatusCheckProbeChannelTest = func(_ context.Context, channel *model.Channel, _ int, testModel string, _ string, _ bool) testResult {
				testedChannels = append(testedChannels, channel.Name)
				testedModels = append(testedModels, testModel)
				if channel.Name == "primary" {
					return testResult{newAPIError: types.NewError(errors.New("upstream down"), types.ErrorCodeBadResponse)}
				}
				return testResult{}
			}
			t.Cleanup(func() {
				common.StatusCheckGroups = previousGroups
				common.StatusCheckFlexibleMode = previousFlexibleMode
				common.MemoryCacheEnabled = previousMemoryCache
				common.RetryTimes = previousRetryTimes
				runStatusCheckProbeChannelTest = previousProbeTest
			})

			require.NoError(t, db.Create(&model.User{
				Username: "status-probe-root",
				Password: "unused",
				Role:     common.RoleRootUser,
				Status:   common.UserStatusEnabled,
				Group:    tt.group,
			}).Error)
			for _, spec := range []struct {
				name     string
				priority int64
			}{{name: "primary", priority: 10}, {name: "backup", priority: 0}} {
				channel := &model.Channel{
					Name:     spec.name,
					Key:      spec.name + "-key",
					Group:    tt.group,
					Models:   "probe-model",
					Status:   common.ChannelStatusEnabled,
					Priority: lo.ToPtr(spec.priority),
				}
				require.NoError(t, db.Create(channel).Error)
				require.NoError(t, db.Create(&model.Ability{Group: tt.group, Model: "probe-model", ChannelId: channel.Id, Enabled: true, Priority: lo.ToPtr(spec.priority)}).Error)
			}
			require.NoError(t, db.Create(&model.StatusCheckProbeState{
				Group:       tt.group,
				LastProbeAt: time.Now().Add(-2 * time.Minute).Unix(),
			}).Error)

			summary, err := runStatusCheckProbeTask(context.Background())
			require.NoError(t, err)
			assert.Equal(t, 1, summary.Tested)
			assert.Equal(t, 1, summary.Succeeded)
			assert.Equal(t, []string{"primary", "backup"}, testedChannels)
			assert.Equal(t, []string{tt.probeModel, tt.probeModel}, testedModels)

			result, err := perfmetrics.QueryStatus(24, []string{tt.group}, nil)
			require.NoError(t, err)
			require.Len(t, result.Groups, 1)
			assert.Equal(t, int64(1), result.Groups[0].RequestCount)
			assert.Equal(t, 100.0, result.Groups[0].Availability)
		})
	}
}

func TestStatusCheckFlexibleProbeGroupsSkipsDegradationGroups(t *testing.T) {
	previousGroups := common.StatusCheckGroups
	previousFlexibleMode := common.StatusCheckFlexibleMode
	previousDegradationMode := common.StatusCheckDegradationMode
	t.Cleanup(func() {
		common.StatusCheckGroups = previousGroups
		common.StatusCheckFlexibleMode = previousFlexibleMode
		common.StatusCheckDegradationMode = previousDegradationMode
	})

	common.StatusCheckGroups = `["default"]`
	common.StatusCheckFlexibleMode = `{"groups":{"default":{"enabled":true,"idle_minutes":5,"max_consecutive_probes":3}}}`
	common.StatusCheckDegradationMode = `{"groups":{"default":{"enabled":true,"models":[{"model":"gpt-5","effort":"high"}]}}}`
	assert.Empty(t, statusCheckFlexibleProbeGroups())

	common.StatusCheckDegradationMode = `{"groups":{"default":{"enabled":false,"models":[{"model":"gpt-5","effort":"high"}]}}}`
	assert.Len(t, statusCheckFlexibleProbeGroups(), 1)
}

func TestRunStatusCheckProbeTaskProbesBeforeTheIdleWindowLapsesUntilTheNextRun(t *testing.T) {
	tests := []struct {
		name        string
		lastProbe   time.Duration
		wantTested  int
		wantSkipped int
	}{
		// The next run starts about 90 seconds later, past the 5-minute window.
		{name: "window lapses before the next run", lastProbe: 4*time.Minute + 30*time.Second, wantTested: 1},
		{name: "window still open at the next run", lastProbe: 3 * time.Minute, wantSkipped: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := setupModelListControllerTestDB(t)
			require.NoError(t, db.AutoMigrate(&model.StatusCheckProbeState{}))

			previousGroups := common.StatusCheckGroups
			previousFlexibleMode := common.StatusCheckFlexibleMode
			previousProbeTest := runStatusCheckProbeChannelTest
			common.StatusCheckGroups = `["default"]`
			common.StatusCheckFlexibleMode = `{"groups":{"default":{"enabled":true,"idle_minutes":5,"max_consecutive_probes":0}}}`
			runStatusCheckProbeChannelTest = func(context.Context, *model.Channel, int, string, string, bool) testResult {
				return testResult{}
			}
			statusCheckProbeLastRunAt.Store(0)
			t.Cleanup(func() {
				common.StatusCheckGroups = previousGroups
				common.StatusCheckFlexibleMode = previousFlexibleMode
				runStatusCheckProbeChannelTest = previousProbeTest
			})

			require.NoError(t, db.Create(&model.User{
				Username: "status-probe-window-root",
				Password: "unused",
				Role:     common.RoleRootUser,
				Status:   common.UserStatusEnabled,
				Group:    "default",
			}).Error)
			require.NoError(t, db.Create(&model.Channel{
				Name:   "status-probe-window-channel",
				Key:    "status-probe-window-key",
				Group:  "default",
				Status: common.ChannelStatusEnabled,
			}).Error)
			require.NoError(t, db.Create(&model.StatusCheckProbeState{
				Group:       "default",
				LastProbeAt: time.Now().Add(-tt.lastProbe).Unix(),
			}).Error)

			summary, err := runStatusCheckProbeTask(context.Background())
			require.NoError(t, err)
			assert.Equal(t, tt.wantTested, summary.Tested)
			assert.Equal(t, tt.wantSkipped, summary.SkippedRecent)
		})
	}
}

func TestRunStatusCheckProbeTaskDoesNotMakeGroupsWaitForASlowProbe(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.StatusCheckProbeState{}))

	previousGroups := common.StatusCheckGroups
	previousFlexibleMode := common.StatusCheckFlexibleMode
	previousProbeTest := runStatusCheckProbeChannelTest
	common.StatusCheckGroups = `["vip","default"]`
	common.StatusCheckFlexibleMode = `{"groups":{"vip":{"enabled":true,"idle_minutes":1,"max_consecutive_probes":0},"default":{"enabled":true,"idle_minutes":1,"max_consecutive_probes":0}}}`
	fastProbed := make(chan struct{})
	slowWaited := true
	runStatusCheckProbeChannelTest = func(_ context.Context, channel *model.Channel, _ int, _ string, _ string, _ bool) testResult {
		if channel.Group == "default" {
			close(fastProbed)
			return testResult{}
		}
		// The slow group's probe only returns once the fast group was probed.
		select {
		case <-fastProbed:
		case <-time.After(5 * time.Second):
			slowWaited = false
		}
		return testResult{}
	}
	statusCheckProbeLastRunAt.Store(0)
	t.Cleanup(func() {
		common.StatusCheckGroups = previousGroups
		common.StatusCheckFlexibleMode = previousFlexibleMode
		runStatusCheckProbeChannelTest = previousProbeTest
	})

	require.NoError(t, db.Create(&model.User{
		Username: "status-probe-parallel-root",
		Password: "unused",
		Role:     common.RoleRootUser,
		Status:   common.UserStatusEnabled,
		Group:    "default",
	}).Error)
	// "vip" is listed first, so a run that probed one group at a time would
	// reach "default" only after the slow probe.
	for _, group := range []string{"vip", "default"} {
		require.NoError(t, db.Create(&model.Channel{
			Name:   group + "-channel",
			Key:    group + "-key",
			Group:  group,
			Status: common.ChannelStatusEnabled,
		}).Error)
		require.NoError(t, db.Create(&model.StatusCheckProbeState{
			Group:       group,
			LastProbeAt: time.Now().Add(-2 * time.Minute).Unix(),
		}).Error)
	}

	summary, err := runStatusCheckProbeTask(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 2, summary.Succeeded)
	assert.True(t, slowWaited, "the fast group was not probed while the slow probe was in flight")
}

func TestRunStatusCheckProbeTaskRecordsAGroupWithoutChannelsAsDown(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.StatusCheckProbeState{}, &model.PerfMetric{}))

	previousGroups := common.StatusCheckGroups
	previousFlexibleMode := common.StatusCheckFlexibleMode
	previousMemoryCache := common.MemoryCacheEnabled
	previousRatios := ratio_setting.GroupRatio2JSONString()
	common.StatusCheckGroups = `["status-no-channel"]`
	common.StatusCheckFlexibleMode = `{"groups":{"status-no-channel":{"enabled":true,"idle_minutes":1,"max_consecutive_probes":0,"model":"probe-model"}}}`
	common.MemoryCacheEnabled = false
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"status-no-channel":1}`))
	statusCheckProbeLastRunAt.Store(0)
	t.Cleanup(func() {
		common.StatusCheckGroups = previousGroups
		common.StatusCheckFlexibleMode = previousFlexibleMode
		common.MemoryCacheEnabled = previousMemoryCache
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previousRatios))
	})

	require.NoError(t, db.Create(&model.User{
		Username: "status-probe-no-channel-root",
		Password: "unused",
		Role:     common.RoleRootUser,
		Status:   common.UserStatusEnabled,
		Group:    "default",
	}).Error)
	lastProbeAt := time.Now().Add(-2 * time.Minute).Unix()
	require.NoError(t, db.Create(&model.StatusCheckProbeState{
		Group:       "status-no-channel",
		LastProbeAt: lastProbeAt,
	}).Error)

	summary, err := runStatusCheckProbeTask(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, summary.NoChannel)
	assert.Zero(t, summary.Tested)

	result, err := perfmetrics.QueryStatus(24, []string{"status-no-channel"}, nil)
	require.NoError(t, err)
	require.Len(t, result.Groups, 1)
	assert.Equal(t, int64(1), result.Groups[0].RequestCount)
	assert.Zero(t, result.Groups[0].Availability)

	// The miss counts as a probe, so the group waits out its idle window
	// instead of being retried on every run.
	var state model.StatusCheckProbeState
	require.NoError(t, db.First(&state, "`group` = ?", "status-no-channel").Error)
	assert.Greater(t, state.LastProbeAt, lastProbeAt)
}

func TestRunStatusCheckProbeTaskStopsWaitingForAnUnansweredProbe(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.StatusCheckProbeState{}, &model.PerfMetric{}))

	previousGroups := common.StatusCheckGroups
	previousFlexibleMode := common.StatusCheckFlexibleMode
	previousRatios := ratio_setting.GroupRatio2JSONString()
	previousProbeTest := runStatusCheckProbeChannelTest
	previousTimeout := statusCheckProbeTimeout
	// A 1-minute idle window is shorter than the spacing between runs, so both
	// groups are due on every run.
	common.StatusCheckGroups = `["status-hung","status-fast"]`
	common.StatusCheckFlexibleMode = `{"groups":{"status-hung":{"enabled":true,"idle_minutes":1,"max_consecutive_probes":0},"status-fast":{"enabled":true,"idle_minutes":1,"max_consecutive_probes":0}}}`
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"status-hung":1,"status-fast":1}`))
	statusCheckProbeTimeout = 50 * time.Millisecond
	// The hung group's upstream ignores cancellation until it is released.
	release := make(chan struct{})
	var hungRequests atomic.Int32
	runStatusCheckProbeChannelTest = func(_ context.Context, channel *model.Channel, _ int, _ string, _ string, _ bool) testResult {
		if channel.Group == "status-hung" {
			hungRequests.Add(1)
			<-release
		}
		return testResult{}
	}
	statusCheckProbeLastRunAt.Store(0)
	t.Cleanup(func() {
		common.StatusCheckGroups = previousGroups
		common.StatusCheckFlexibleMode = previousFlexibleMode
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previousRatios))
		runStatusCheckProbeChannelTest = previousProbeTest
		statusCheckProbeTimeout = previousTimeout
	})

	require.NoError(t, db.Create(&model.User{
		Username: "status-probe-hung-root",
		Password: "unused",
		Role:     common.RoleRootUser,
		Status:   common.UserStatusEnabled,
		Group:    "default",
	}).Error)
	for _, group := range []string{"status-hung", "status-fast"} {
		require.NoError(t, db.Create(&model.Channel{
			Name:   group + "-channel",
			Key:    group + "-key",
			Group:  group,
			Status: common.ChannelStatusEnabled,
		}).Error)
		require.NoError(t, db.Create(&model.StatusCheckProbeState{
			Group:       group,
			LastProbeAt: time.Now().Add(-2 * time.Minute).Unix(),
		}).Error)
	}

	steps := []struct {
		name             string
		release          bool
		wantSucceeded    int
		wantTimedOut     int
		wantHungRequests int32
	}{
		{name: "the run ends at the time limit", wantSucceeded: 1, wantTimedOut: 1, wantHungRequests: 1},
		{name: "no second request while the first is still out", wantSucceeded: 1, wantTimedOut: 1, wantHungRequests: 1},
		{name: "probed again once the first returned", release: true, wantSucceeded: 2, wantHungRequests: 2},
	}
	for _, step := range steps {
		if step.release {
			close(release)
			require.Eventually(t, func() bool {
				_, out := statusCheckProbesInFlight.Load("status-hung")
				return !out
			}, 5*time.Second, time.Millisecond, step.name)
		}
		summary, err := runStatusCheckProbeTask(context.Background())
		require.NoError(t, err, step.name)
		assert.Equal(t, 2, summary.Tested, step.name)
		assert.Equal(t, step.wantSucceeded, summary.Succeeded, step.name)
		assert.Equal(t, step.wantTimedOut, summary.Failed, step.name)
		assert.Equal(t, step.wantTimedOut, summary.TimedOut, step.name)
		assert.Equal(t, step.wantHungRequests, hungRequests.Load(), step.name)
	}

	// Each run left a sample, so the unanswered group shows as down instead of
	// as a group without requests.
	result, err := perfmetrics.QueryStatus(24, []string{"status-hung", "status-fast"}, nil)
	require.NoError(t, err)
	require.Len(t, result.Groups, 2)
	assert.Equal(t, int64(3), result.Groups[0].RequestCount)
	assert.InDelta(t, 33.33, result.Groups[0].Availability, 0.01)
	assert.Equal(t, int64(3), result.Groups[1].RequestCount)
	assert.Equal(t, 100.0, result.Groups[1].Availability)
}

func TestRunStatusCheckProbeTaskProbesEveryDueGroupAtOnce(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.StatusCheckProbeState{}))

	// More groups than any small worker limit would let through at once.
	const groupCount = 12
	groups := make([]string, 0, groupCount)
	for i := range groupCount {
		groups = append(groups, fmt.Sprintf("status-wide-%d", i))
	}
	previousGroups := common.StatusCheckGroups
	previousFlexibleMode := common.StatusCheckFlexibleMode
	previousRatios := ratio_setting.GroupRatio2JSONString()
	previousProbeTest := runStatusCheckProbeChannelTest
	groupsJSON, err := common.Marshal(groups)
	require.NoError(t, err)
	common.StatusCheckGroups = string(groupsJSON)
	ratios := []string{`"default":1`}
	probes := make([]string, 0, groupCount)
	for _, group := range groups {
		ratios = append(ratios, `"`+group+`":1`)
		probes = append(probes, `"`+group+`":{"enabled":true,"idle_minutes":1,"max_consecutive_probes":0}`)
	}
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString("{"+strings.Join(ratios, ",")+"}"))
	common.StatusCheckFlexibleMode = `{"groups":{` + strings.Join(probes, ",") + `}}`
	// Each probe only returns once every group's probe has been sent.
	var sent atomic.Int32
	var queued atomic.Bool
	allSent := make(chan struct{})
	runStatusCheckProbeChannelTest = func(context.Context, *model.Channel, int, string, string, bool) testResult {
		if sent.Add(1) == groupCount {
			close(allSent)
		}
		select {
		case <-allSent:
		case <-time.After(5 * time.Second):
			queued.Store(true)
		}
		return testResult{}
	}
	statusCheckProbeLastRunAt.Store(0)
	t.Cleanup(func() {
		common.StatusCheckGroups = previousGroups
		common.StatusCheckFlexibleMode = previousFlexibleMode
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previousRatios))
		runStatusCheckProbeChannelTest = previousProbeTest
	})

	require.NoError(t, db.Create(&model.User{
		Username: "status-probe-wide-root",
		Password: "unused",
		Role:     common.RoleRootUser,
		Status:   common.UserStatusEnabled,
		Group:    "default",
	}).Error)
	for _, group := range groups {
		require.NoError(t, db.Create(&model.Channel{
			Name:   group + "-channel",
			Key:    group + "-key",
			Group:  group,
			Status: common.ChannelStatusEnabled,
		}).Error)
		require.NoError(t, db.Create(&model.StatusCheckProbeState{
			Group:       group,
			LastProbeAt: time.Now().Add(-2 * time.Minute).Unix(),
		}).Error)
	}

	summary, err := runStatusCheckProbeTask(context.Background())
	require.NoError(t, err)
	assert.Equal(t, groupCount, summary.Succeeded)
	assert.False(t, queued.Load(), "a group's probe waited for another group's probe to finish")
}

func TestRunStatusCheckDegradationTaskRunsDueChecksAtOnce(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.StatusCheckDegradationResult{}))

	previousGroups := common.StatusCheckGroups
	previousDegradationMode := common.StatusCheckDegradationMode
	previousMemoryCache := common.MemoryCacheEnabled
	previousChannelTest := runStatusCheckDegradationChannelTest
	common.StatusCheckGroups = `["default"]`
	// The slow model is listed first, so checks run one at a time would reach
	// the fast model only after it.
	common.StatusCheckDegradationMode = `{"groups":{"default":{"enabled":true,"interval_minutes":30,"models":[{"model":"slow-model","effort":""},{"model":"fast-model","effort":""}]}}}`
	common.MemoryCacheEnabled = false
	fastAsked := make(chan struct{})
	var slowWaited atomic.Bool
	slowWaited.Store(true)
	runStatusCheckDegradationChannelTest = func(_ context.Context, _ *model.Channel, _ int, testModel string, _ string, _ bool, _ int, _ dto.Request) testResult {
		answer := testResult{responseBody: []byte(`{"object":"chat.completion","choices":[{"message":{"role":"assistant","content":"21"}}]}`)}
		if testModel == "fast-model" {
			close(fastAsked)
			return answer
		}
		// The slow model only answers once the fast model was asked.
		select {
		case <-fastAsked:
		case <-time.After(5 * time.Second):
			slowWaited.Store(false)
		}
		return answer
	}
	t.Cleanup(func() {
		common.StatusCheckGroups = previousGroups
		common.StatusCheckDegradationMode = previousDegradationMode
		common.MemoryCacheEnabled = previousMemoryCache
		runStatusCheckDegradationChannelTest = previousChannelTest
	})

	require.NoError(t, db.Create(&model.User{
		Username: "status-degradation-parallel-root",
		Password: "unused",
		Role:     common.RoleRootUser,
		Status:   common.UserStatusEnabled,
		Group:    "default",
	}).Error)
	channel := &model.Channel{
		Name:   "status-degradation-parallel-channel",
		Key:    "status-degradation-parallel-key",
		Group:  "default",
		Models: "slow-model,fast-model",
		Status: common.ChannelStatusEnabled,
	}
	require.NoError(t, db.Create(channel).Error)
	for _, modelName := range []string{"slow-model", "fast-model"} {
		require.NoError(t, db.Create(&model.Ability{Group: "default", Model: modelName, ChannelId: channel.Id, Enabled: true}).Error)
	}

	summary, err := runStatusCheckDegradationTask(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 2, summary.Passed)
	assert.True(t, slowWaited.Load(), "the fast model was not asked while the slow check was in flight")
}

func TestChannelDegradationAstraWireAndVerdict(t *testing.T) {
	user, _ := setupResponsesWSRequestTest(t)
	require.NoError(t, model.DB.AutoMigrate(&model.Channel{}, &model.StatusCheckDegradationResult{}, &model.Log{}))
	service.InitHttpClient()
	prices := ratio_setting.ModelPrice2JSONString()
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"provider/gpt-6.3-astra-high":0.01,"gpt-6.3-astra":0.01}`))
	t.Cleanup(func() { require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(prices)) })
	previousTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = previousTimeout })
	var requests atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/responses", r.URL.Path)
		var body dto.OpenAIResponsesRequest
		if !assert.NoError(t, common.DecodeJson(r.Body, &body)) || !assert.NotNil(t, body.Reasoning) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		assert.Equal(t, "disabled", body.Reasoning.Effort)
		assert.Equal(t, "gpt-6.3-astra", body.Model)
		assert.NotContains(t, string(body.Input), "糖果")
		switch requests.Add(1) {
		case 1, 4:
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"message":"Unsupported value: 'disabled' is not supported with the 'gpt-6.3-astra' model. Supported values are: 'none', 'low', 'medium', 'high', 'xhigh', and 'max'.","param":"reasoning.effort","code":"unsupported_value"}}`)
		case 2:
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: "+`{"type":"response.completed","response":{"object":"response","id":"resp_test","status":"completed","usage":{"input_tokens":2,"output_tokens":1,"total_tokens":3}}}`+"\n\n")
		default:
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"error":{"message":"requests disabled due to rate limit"}}`)
		}
	}))
	defer upstream.Close()
	channel := &model.Channel{Type: constant.ChannelTypeOpenAI, Name: "astra", Key: "fixture-key", BaseURL: &upstream.URL,
		Models: "provider/gpt-6.3-astra-high", ModelMapping: lo.ToPtr(`{"provider/gpt-6.3-astra-high":"gpt-6.3-astra"}`)}
	require.NoError(t, model.DB.Create(channel).Error)
	router := gin.New()
	router.POST("/:id/degradation", func(c *gin.Context) { c.Set("id", user.Id); TestChannelDegradation(c) })
	// An auto check runs the Astra test on an Astra model and keeps its
	// conclusive verdict.
	for _, tc := range []struct{ body, status, method string }{
		{`{"model":"unknown-model"}`, "", ""},
		{`{"model":"provider/gpt-6.3-astra-high","method":"bad"}`, "", ""},
		{`{"model":"provider/gpt-6.3-astra-high","effort":"high"}`, "degraded", "astra"},
		{`{"model":"provider/gpt-6.3-astra-high","method":"astra"}`, "passed", "astra"},
		{`{"model":"provider/gpt-6.3-astra-high","method":"astra"}`, "error", "astra"},
		{`{"model":"provider/gpt-6.3-astra-high","method":"auto"}`, "degraded", "astra"},
	} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/"+strconv.Itoa(channel.Id)+"/degradation", strings.NewReader(tc.body)))
		var got struct {
			Success bool               `json:"success"`
			Data    degradationVerdict `json:"data"`
		}
		require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &got))
		assert.Equal(t, tc.status != "", got.Success)
		assert.Equal(t, tc.status, got.Data.Status)
		assert.Equal(t, tc.method, got.Data.Method)
		assert.False(t, got.Data.Fallback)
		assert.NotContains(t, recorder.Body.String(), "fixture-key")
		assert.NotContains(t, recorder.Body.String(), "Supported values")
	}
	assert.EqualValues(t, 4, requests.Load())
	var count int64
	require.NoError(t, model.DB.Model(&model.StatusCheckDegradationResult{}).Count(&count).Error)
	assert.Zero(t, count)

	// A client that accepts an event stream gets the progress events and then
	// the API response as the last event. When the Astra test of an auto check
	// fails, the check falls back to a fingerprint.
	t.Setenv("LMFPD_DATA_DIR", t.TempDir())
	request := httptest.NewRequest(http.MethodPost, "/"+strconv.Itoa(channel.Id)+"/degradation", strings.NewReader(`{"model":"provider/gpt-6.3-astra-high","method":"auto"}`))
	request.Header.Set("Accept", "text/event-stream")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	assert.Equal(t, "text/event-stream", recorder.Header().Get("Content-Type"))
	var events []string
	for line := range strings.SplitSeq(recorder.Body.String(), "\n") {
		if event, ok := strings.CutPrefix(line, "data: "); ok {
			events = append(events, event)
		}
	}
	require.Len(t, events, 3)
	assert.JSONEq(t, `{"stage":"fallback"}`, events[0])
	assert.JSONEq(t, `{"stage":"loading"}`, events[1])
	assert.JSONEq(t, `{"success":true,"message":"","data":{"status":"error","reason":"reference_unavailable","method":"fingerprint","fallback":true}}`, events[2])
	assert.EqualValues(t, 5, requests.Load())
}

func TestChannelDegradationAcceptsEveryChannelType(t *testing.T) {
	user, _ := setupResponsesWSRequestTest(t)
	require.NoError(t, model.DB.AutoMigrate(&model.Channel{}, &model.Ability{}, &model.StatusCheckDegradationResult{}))
	previousChannelTest := runStatusCheckDegradationChannelTest
	t.Cleanup(func() { runStatusCheckDegradationChannelTest = previousChannelTest })
	var testedModels []string
	runStatusCheckDegradationChannelTest = func(_ context.Context, _ *model.Channel, _ int, testModel string, _ string, _ bool, _ int, _ dto.Request) testResult {
		testedModels = append(testedModels, testModel)
		return testResult{responseBody: []byte(`{"object":"chat.completion","choices":[{"message":{"content":"21"}}]}`)}
	}
	claude := &model.Channel{Type: constant.ChannelTypeAnthropic, Status: common.ChannelStatusEnabled, Name: "claude", Key: "fixture-key", Models: "claude-fixture", Group: "default"}
	require.NoError(t, claude.Insert())
	ordinary := &model.Channel{Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled, Name: "ordinary", Key: "fixture-key", Models: "gpt-4.1-mini", Group: "default"}
	require.NoError(t, ordinary.Insert())
	// An empty model list serves every model of the referenced groups.
	reference := &model.Channel{Type: constant.ChannelTypeGroupReference, Status: common.ChannelStatusEnabled, Name: "reference", Group: "vip", OtherSettings: `{"reference_groups":["default"]}`}
	require.NoError(t, reference.Insert())
	router := gin.New()
	router.POST("/:id/degradation", func(c *gin.Context) { c.Set("id", user.Id); TestChannelDegradation(c) })
	for _, tc := range []struct {
		channelID int
		body      string
		status    string
	}{
		{claude.Id, `{"model":"claude-fixture","method":"candy"}`, "passed"},
		{reference.Id, `{"model":"gpt-4.1-mini","method":"candy"}`, "passed"},
		{reference.Id, `{"model":"not-served","method":"candy"}`, ""},
	} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/"+strconv.Itoa(tc.channelID)+"/degradation", strings.NewReader(tc.body)))
		var got struct {
			Success bool               `json:"success"`
			Data    degradationVerdict `json:"data"`
		}
		require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &got))
		assert.Equal(t, tc.status != "", got.Success, tc.body)
		assert.Equal(t, tc.status, got.Data.Status, tc.body)
	}
	assert.Equal(t, []string{"claude-fixture", "gpt-4.1-mini"}, testedModels)
}

func TestDegradationAstraStreamErrors(t *testing.T) {
	for _, tc := range []struct{ payload, status string }{
		{`{"type":"response.failed","response":{"error":{"message":"Unsupported value: ‘disabled’ is not supported with the ‘gpt-6.3-astra’ model."}}}`, "degraded"},
		{`{"type":"response.done","response":{"status":"failed","error":{"message":"Unsupported value: 'disabled' is not supported with the 'gpt-6.3-astra' model."}}}`, "degraded"},
		{`{"type":"response.failed","response":{"error":{"message":"Unsupported value: 'high' is not supported with the 'gpt-6.3-astra' model."}}}`, "error"},
		{`{"type":"response.created","response":{"status":"in_progress"}}`, "error"},
		{`{"type":"error","message":"overloaded"}`, "error"},
	} {
		verdict, attempt := judgeAstraProbe(testResult{responseBody: []byte("data: " + tc.payload + "\n\n")})
		assert.Equal(t, tc.status, verdict.Status)
		if tc.status == "degraded" {
			assert.NoError(t, attempt.localErr)
			assert.Nil(t, attempt.newAPIError)
		}
	}
}

func TestFingerprintRetriesOnlyFailedSamplesOnceAndReportsProgress(t *testing.T) {
	previous := runStatusCheckDegradationChannelTest
	t.Cleanup(func() { runStatusCheckDegradationChannelTest = previous })
	valid := testResult{responseBody: []byte(`{"choices":[{"message":{"content":"` + strings.Repeat("21 333 ", 90) + `"},"finish_reason":"stop"}]}`)}
	insufficient := testResult{responseBody: []byte(`{"choices":[{"message":{"content":"21 333"}}]}`)}
	failed := testResult{responseBody: []byte("data: " + `{"type":"response.output_text.delta","delta":"` + strings.Repeat("21 333 ", 150) + `"}` +
		"\n\ndata: " + `{"type":"response.done","response":{"status":"failed","error":{"message":"overloaded"}}}`)}
	// Reports read state:count:attempt. Only complete SSE lines are counted
	// while a reply streams.
	for _, tc := range []struct {
		name    string
		replies []testResult
		success bool
		reports []string
	}{
		{"valid", []testResult{valid}, true, []string{"waiting:0:1", "done:180:1"}},
		{"too few numbers", []testResult{insufficient, valid}, true, []string{"waiting:0:1", "waiting:0:2", "done:180:2"}},
		{"failed after all numbers arrived", []testResult{failed, valid}, true, []string{"waiting:0:1", "streaming:300:1", "waiting:0:2", "done:180:2"}},
		{"interrupted stream", []testResult{{responseBody: []byte("data: " + `{"choices":[{"delta":{"content":"` + strings.Repeat("21 333 ", 90) + `"}}]}` + "\n\ndata: " + `{"choices":[{"delta":{"content":"21 3"}}]}`)}, valid}, true,
			[]string{"waiting:0:1", "streaming:180:1", "waiting:0:2", "done:180:2"}},
		{"transport failure", []testResult{{localErr: errors.New("upstream unavailable")}, valid}, true, []string{"waiting:0:1", "waiting:0:2", "done:180:2"}},
		{"exhausted", []testResult{insufficient, insufficient}, false, []string{"waiting:0:1", "waiting:0:2", "failed:2:2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			runStatusCheckDegradationChannelTest = func(ctx context.Context, _ *model.Channel, _ int, _ string, _ string, _ bool, _ int, req dto.Request) testResult {
				require.Less(t, calls, len(tc.replies))
				chat := req.(*dto.GeneralOpenAIRequest)
				assert.Equal(t, "sample", chat.Messages[0].Content)
				assert.Equal(t, "low", chat.ReasoningEffort)
				calls++
				reply := tc.replies[calls-1]
				observe, ok := ctx.Value(testStreamObserverKey{}).(func([]byte))
				require.True(t, ok)
				observe(reply.responseBody)
				return reply
			}
			var reports []string
			report := func(state string, count, attempt int) {
				reports = append(reports, fmt.Sprintf("%s:%d:%d", state, count, attempt))
			}
			output, _ := sampleFingerprint(t.Context(), &model.Channel{}, 1, model.StatusCheckDegradationKey{Model: "gpt-5.5", Method: "fingerprint", Effort: "low"}, lmfpd.Challenge{ExpectedCount: 300, Prompt: "sample"}, time.Now(), report)
			assert.Equal(t, len(tc.replies), calls)
			assert.Equal(t, tc.success, output.Text != "")
			assert.Equal(t, tc.reports, reports)
		})
	}
}

func TestFingerprintRequiresCompleteRankingAndKnownTarget(t *testing.T) {
	analysis := &lmfpd.Analysis{Decision: "scored", UsedOutputs: 3, Prediction: "gpt-5.6-luna", Probability: lo.ToPtr(0.92),
		Results: []lmfpd.AnalysisResult{{Model: "gpt-5.6-luna"}, {Model: "gpt-6.3-astra"}}}
	for _, tc := range []struct{ modelName, status string }{
		{"vendor/gpt-5.6-luna", "passed"},
		{"vendor/gpt-6.3-astra-latest", "degraded"},
		{"unlisted", "error"},
		{"gpt-5.6-luna-mini", "error"},
	} {
		got := judgeModelFingerprint(tc.modelName, analysis)
		assert.Equal(t, tc.status, got.Status)
		assert.Equal(t, "gpt-5.6-luna", got.Answer)
		assert.Equal(t, lo.ToPtr(0.92), got.Confidence)
	}
	analysis.Decision = "partial"
	assert.Equal(t, "error", judgeModelFingerprint("gpt-6.3-astra", analysis).Status)

	// gpt-6.1-sol has the weights of gpt-6-astra, which Dubias lists for both.
	analysis = &lmfpd.Analysis{Decision: "scored", UsedOutputs: 3, Prediction: "gpt-6-astra",
		Results: []lmfpd.AnalysisResult{{Model: "gpt-6-astra"}, {Model: "gpt-6.2-sol"}}}
	for _, tc := range []struct{ modelName, status string }{
		{"vendor/gpt-6.1-sol", "passed"},
		{"gpt-6.1-sol-high", "passed"},
		{"gpt-6.2-sol", "degraded"},
	} {
		assert.Equal(t, tc.status, judgeModelFingerprint(tc.modelName, analysis).Status, tc.modelName)
	}
}
