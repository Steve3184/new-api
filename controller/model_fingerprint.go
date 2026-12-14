package controller

import (
	"context"
	"os"
	"strings"
	"sync"
	"time"

	lmfpd "github.com/Ikaleio/dubias/sdk/go"
	"github.com/QuantumNous/new-api/model"
	perfmetrics "github.com/QuantumNous/new-api/pkg/perf_metrics"
	"github.com/QuantumNous/new-api/setting/reasoning"
	"github.com/bytedance/gopkg/util/gopool"
	"golang.org/x/sync/singleflight"
)

// The SDK handles the reference cache and its refresh. Coalesce cold loads
// when several monitored models become due together. Only public reference
// data is fetched by the SDK, never channel credentials or model answers.
var fingerprintLoads singleflight.Group

func probeModelFingerprint(ctx context.Context, channel *model.Channel, userID int, key model.StatusCheckDegradationKey) (degradationVerdict, testResult) {
	start := time.Now()
	failed := degradationVerdict{Status: model.StatusCheckDegradationError}
	dir := os.Getenv("LMFPD_DATA_DIR")
	loaded := fingerprintLoads.DoChan(dir, func() (any, error) {
		loadCtx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		opts := lmfpd.LoadOptions{}
		if dir != "" {
			opts.Sources = []string{dir}
		}
		return lmfpd.Load(loadCtx, opts)
	})
	var detector *lmfpd.Detector
	select {
	case <-ctx.Done():
		return failed, testResult{localErr: ctx.Err()}
	case result := <-loaded:
		if result.Err != nil {
			failed.Reason = "reference_unavailable"
			return failed, testResult{}
		}
		detector = result.Val.(*lmfpd.Detector)
	}

	// A round must sample one account, even when the channel rotates keys.
	if channel.ChannelInfo.IsMultiKey {
		selected, _, err := channel.GetNextEnabledKey()
		if err != nil {
			return failed, testResult{newAPIError: err}
		}
		pinned := *channel
		pinned.Key, pinned.Keys, pinned.ChannelInfo = selected, nil, model.ChannelInfo{}
		channel = &pinned
	}
	challenges, err := lmfpd.GenerateChallenges(3)
	if err != nil {
		return failed, testResult{localErr: err}
	}
	outputs := make([]lmfpd.Output, len(challenges))
	results := make([]testResult, len(challenges))
	var wg sync.WaitGroup
	for i, challenge := range challenges {
		wg.Add(1)
		gopool.Go(func() {
			defer wg.Done()
			sampleChannel := *channel
			outputs[i], results[i] = sampleFingerprint(ctx, &sampleChannel, userID, key, challenge, start)
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return failed, testResult{localErr: err}
	}
	var result testResult
	for i, sample := range results {
		if sample.localErr != nil || sample.newAPIError != nil {
			failed.Reason = "sampling_failed"
			return failed, sample
		}
		if outputs[i].Text == "" {
			failed.Reason = "sampling_failed"
		}
		if sample.ttftMs > 0 && (result.ttftMs == 0 || sample.ttftMs < result.ttftMs) {
			result.ttftMs = sample.ttftMs
		}
	}
	if failed.Reason != "" {
		return failed, result
	}
	analysis, err := detector.Analyze(outputs, false)
	if err != nil {
		return failed, result
	}
	return judgeModelFingerprint(key.Model, analysis), result
}

func sampleFingerprint(ctx context.Context, channel *model.Channel, userID int, key model.StatusCheckDegradationKey, challenge lmfpd.Challenge, startedAt time.Time) (lmfpd.Output, testResult) {
	var result testResult
	// Match Dubias' minimumNumbers: at least 80 and 55% of the requested
	// count. Retry only this failed sample once, keeping the other replies.
	minimum := max(80, (challenge.ExpectedCount*55+99)/100)
	for range 2 {
		if err := ctx.Err(); err != nil {
			return lmfpd.Output{}, testResult{localErr: err}
		}
		endpoint, request := buildDegradationRequest(channel, key, challenge.Prompt)
		offset := time.Since(startedAt).Milliseconds()
		result = runStatusCheckDegradationChannelTest(ctx, channel, userID, key.Model, endpoint, true, -1, request)
		if result.localErr != nil || result.newAPIError != nil {
			continue
		}
		if result.ttftMs > 0 {
			result.ttftMs += offset
		}
		response := parseDegradationResponse(result.responseBody)
		count := len(lmfpd.ParseNumbers(response.text))
		if !response.failed && count >= minimum && (response.completed || count >= challenge.ExpectedCount) {
			return lmfpd.Output{Text: response.text, ExpectedCount: challenge.ExpectedCount}, result
		}
	}
	return lmfpd.Output{}, result
}

func judgeModelFingerprint(name string, analysis *lmfpd.Analysis) degradationVerdict {
	verdict := degradationVerdict{Status: model.StatusCheckDegradationError}
	if analysis.Decision != "scored" || analysis.UsedOutputs != 3 || analysis.Prediction == "" {
		verdict.Reason = "unscorable"
		return verdict
	}
	verdict.Answer = analysis.Prediction
	verdict.Confidence = analysis.Probability
	// Dubias ranks only its known models. Do not mistake an unlisted
	// variant such as gpt-4o-mini for its parent just because IDs overlap.
	if perfmetrics.IsAstraModel(name) {
		name = "gpt-6.3-astra"
	} else {
		name = reasoning.BaseModelName(strings.ToLower(name))
		name = name[strings.LastIndex(name, "/")+1:]
		name = strings.TrimSuffix(name, "-latest")
	}
	for _, candidate := range analysis.Results {
		if !strings.EqualFold(name, candidate.Model) {
			continue
		}
		verdict.Status = model.StatusCheckDegradationDegraded
		if analysis.Prediction == candidate.Model {
			verdict.Status = model.StatusCheckDegradationPassed
		}
		return verdict
	}
	verdict.Reason = "unknown_model"
	return verdict
}
