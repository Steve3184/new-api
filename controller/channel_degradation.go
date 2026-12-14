package controller

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	perfmetrics "github.com/QuantumNous/new-api/pkg/perf_metrics"
	"github.com/QuantumNous/new-api/relay/helper"

	"github.com/gin-gonic/gin"
)

// Only the verdict and short evidence are exposed. Channel errors can contain
// upstream URLs and response bodies, which must not reach the status page.
type degradationVerdict struct {
	Status     string   `json:"status"`
	Answer     string   `json:"answer,omitempty"`
	Confidence *float64 `json:"confidence,omitempty"`
	Reason     string   `json:"reason,omitempty"`
	// Method is the test that decided the check, and Fallback says an auto
	// check fingerprinted the model after the Astra test failed.
	Method   string `json:"method,omitempty"`
	Fallback bool   `json:"fallback,omitempty"`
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
	// Every channel type can be checked; the probe goes through the normal
	// channel test, which converts the request for the channel. A group
	// reference with an empty list serves its referenced groups' models.
	served := channel.GetModels()
	if len(served) == 0 && channel.IsGroupReference() {
		if served, err = model.GroupReferenceModels(channel); err != nil {
			common.ApiError(c, err)
			return
		}
	}
	if !slices.ContainsFunc(served, func(name string) bool {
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
	// A client that accepts an event stream gets each progress update as an
	// event and the API response as the last one. The check outlives the
	// response only until the client disconnects.
	if !strings.Contains(c.GetHeader("Accept"), "text/event-stream") {
		verdict, _ := probeDegradationCheck(c.Request.Context(), channel, testUserID, entry.Key(""), nil)
		common.ApiSuccess(c, verdict)
		return
	}
	helper.SetEventStreamHeaders(c)
	var mu sync.Mutex
	verdict, _ := probeDegradationCheck(c.Request.Context(), channel, testUserID, entry.Key(""), func(update degradationProgress) {
		mu.Lock()
		defer mu.Unlock()
		_ = helper.ObjectData(c, update)
	})
	_ = helper.ObjectData(c, gin.H{"success": true, "message": "", "data": verdict})
}

// probeDegradationCheck runs one check on a channel, choosing the test of an
// auto check: Astra on a 6.3 Astra model, a fingerprint on any other. When
// that Astra test fails, it reports the fallback stage and fingerprints the
// model on the same channel. The verdict names the test that decided it.
func probeDegradationCheck(ctx context.Context, channel *model.Channel, userID int, key model.StatusCheckDegradationKey, progress func(degradationProgress)) (degradationVerdict, testResult) {
	auto := key.Method == perfmetrics.DegradationAuto
	if auto {
		key.Method = perfmetrics.DegradationFingerprint
		if perfmetrics.IsAstraModel(key.Model) {
			key.Method = perfmetrics.DegradationAstra
		}
	}
	verdict, result := probeChannelDegradation(ctx, channel, userID, key, progress)
	if auto && key.Method == perfmetrics.DegradationAstra && verdict.Status == model.StatusCheckDegradationError && ctx.Err() == nil {
		if progress != nil {
			progress(degradationProgress{Stage: "fallback"})
		}
		key.Method = perfmetrics.DegradationFingerprint
		verdict, result = probeChannelDegradation(ctx, channel, userID, key, progress)
		verdict.Fallback = true
	}
	verdict.Method = key.Method
	return verdict, result
}

// A conclusive mismatch ends the priority chain just like a correct answer.
// Only actual transport/relay failures should try a lower-priority channel.
// progress, when not nil, receives the live state of a fingerprint check.
func probeChannelDegradation(ctx context.Context, channel *model.Channel, userID int, key model.StatusCheckDegradationKey, progress func(degradationProgress)) (degradationVerdict, testResult) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	failed := degradationVerdict{Status: model.StatusCheckDegradationError}
	if err := ctx.Err(); err != nil {
		return failed, testResult{localErr: err}
	}
	if key.Method == perfmetrics.DegradationFingerprint {
		if progress == nil {
			progress = func(degradationProgress) {}
		}
		return probeModelFingerprint(ctx, channel, userID, key, progress)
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
