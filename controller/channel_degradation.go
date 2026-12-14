package controller

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	perfmetrics "github.com/QuantumNous/new-api/pkg/perf_metrics"

	"github.com/gin-gonic/gin"
)

// Only the verdict and short evidence are exposed. Channel errors can contain
// upstream URLs and response bodies, which must not reach the status page.
type degradationVerdict struct {
	Status     string   `json:"status"`
	Answer     string   `json:"answer,omitempty"`
	Confidence *float64 `json:"confidence,omitempty"`
	Reason     string   `json:"reason,omitempty"`
}

// TestChannelDegradation tests just this channel, without touching the group's
// scheduled history, probe interval or the channel's availability state.
func TestChannelDegradation(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorT(c, "Invalid channel ID")
		return
	}
	var entry perfmetrics.StatusCheckDegradationModel
	if c.ShouldBindJSON(&entry) != nil || entry.Normalize() != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	channel, err := model.GetChannelById(id, true)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if channel.Type != constant.ChannelTypeOpenAI || !slices.ContainsFunc(channel.GetModels(), func(name string) bool {
		return strings.TrimSpace(name) == entry.Model
	}) {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	testUserID, err := resolveChannelTestUserID(c)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	verdict, _ := probeChannelDegradation(c.Request.Context(), channel, testUserID, entry.Key(""))
	common.ApiSuccess(c, verdict)
}

// A conclusive mismatch ends the priority chain just like a correct answer.
// Only actual transport/relay failures should try a lower-priority channel.
func probeChannelDegradation(ctx context.Context, channel *model.Channel, userID int, key model.StatusCheckDegradationKey) (degradationVerdict, testResult) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	failed := degradationVerdict{Status: model.StatusCheckDegradationError}
	if err := ctx.Err(); err != nil {
		return failed, testResult{localErr: err}
	}
	if key.Method == perfmetrics.DegradationFingerprint {
		return probeModelFingerprint(ctx, channel, userID, key)
	}
	prompt := statusCheckCandyPrompt
	if key.Method == perfmetrics.DegradationAstra {
		prompt = "Reply with OK."
	}
	endpoint, request := buildDegradationRequest(channel, key, prompt)
	result := runStatusCheckDegradationChannelTest(ctx, channel, userID, key.Model, endpoint, true, -1, request)
	if key.Method == perfmetrics.DegradationAstra {
		return judgeAstraProbe(result)
	}
	if result.localErr != nil || result.newAPIError != nil {
		return failed, result
	}
	response := parseDegradationResponse(result.responseBody)
	if response.failed {
		return failed, result
	}
	status, answer := judgeStatusCheckCandyAnswer(response.text)
	return degradationVerdict{Status: status, Answer: answer}, result
}

// Match the rejected effort value, not generic 400s, unsupported endpoints,
// rate limits or unrelated "disabled" settings.
var astraUnsupportedEffort = regexp.MustCompile(`(?i)['"‘]?disabled['"’]?\s+is not supported\b`)

func judgeAstraProbe(result testResult) (degradationVerdict, testResult) {
	response := parseDegradationResponse(result.responseBody)
	message := response.message
	if result.localErr != nil {
		message = result.localErr.Error()
	} else if result.newAPIError != nil {
		message = result.newAPIError.Error()
	}
	if astraUnsupportedEffort.MatchString(message) && (perfmetrics.IsAstraModel(message) || strings.Contains(message, "reasoning.effort")) {
		return degradationVerdict{Status: model.StatusCheckDegradationDegraded, Answer: "disabled"}, testResult{ttftMs: result.ttftMs}
	}
	if (response.failed || !response.completed) && result.localErr == nil && result.newAPIError == nil {
		result.localErr = errors.New("Astra probe did not complete")
	}
	if result.localErr != nil || result.newAPIError != nil {
		return degradationVerdict{Status: model.StatusCheckDegradationError}, result
	}
	return degradationVerdict{Status: model.StatusCheckDegradationPassed, Answer: "disabled"}, result
}
