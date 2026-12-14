package controller

import (
	"bytes"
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

// degradationProgress is one live update of a manual check: an auto check
// falls back to a fingerprint, the reference data is loading, or a sample
// changed.
type degradationProgress struct {
	Stage  string             `json:"stage"`
	Sample *fingerprintSample `json:"sample,omitempty"`
}

// fingerprintSample is the state of one challenge reply: waiting for numbers,
// streaming, done or failed. Count is the numbers received so far, capped at
// Expected; Attempt is 2 while the retry runs.
type fingerprintSample struct {
	Index    int    `json:"index"`
	State    string `json:"state"`
	Count    int    `json:"count"`
	Expected int    `json:"expected"`
	Attempt  int    `json:"attempt"`
}

func probeModelFingerprint(ctx context.Context, channel *model.Channel, userID int, key model.StatusCheckDegradationKey, progress func(degradationProgress)) (degradationVerdict, testResult) {
	start := time.Now()
	failed := degradationVerdict{Status: model.StatusCheckDegradationError}
	progress(degradationProgress{Stage: "loading"})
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
			report := func(state string, count, attempt int) {
				progress(degradationProgress{Stage: "sampling", Sample: &fingerprintSample{
					Index: i, State: state, Count: count, Expected: challenge.ExpectedCount, Attempt: attempt,
				}})
			}
			outputs[i], results[i] = sampleFingerprint(ctx, &sampleChannel, userID, key, challenge, start, report)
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

// report receives the sample's state, numbers received and attempt as the
// reply streams in.
func sampleFingerprint(ctx context.Context, channel *model.Channel, userID int, key model.StatusCheckDegradationKey, challenge lmfpd.Challenge, startedAt time.Time, report func(state string, count, attempt int)) (lmfpd.Output, testResult) {
	var result testResult
	count := 0
	// Match Dubias' minimumNumbers: at least 80 and 55% of the requested
	// count. Retry only this failed sample once, keeping the other replies.
	minimum := max(80, (challenge.ExpectedCount*55+99)/100)
	for attempt := 1; attempt <= 2; attempt++ {
		if err := ctx.Err(); err != nil {
			return lmfpd.Output{}, testResult{localErr: err}
		}
		report("waiting", 0, attempt)
		stream := &fingerprintStream{expected: challenge.ExpectedCount, report: func(count int) { report("streaming", count, attempt) }}
		endpoint, request := buildDegradationRequest(channel, key, challenge.Prompt)
		offset := time.Since(startedAt).Milliseconds()
		result = runStatusCheckDegradationChannelTest(withTestStreamObserver(ctx, stream.observe), channel, userID, key.Model, endpoint, true, -1, request)
		count = stream.settle()
		if result.localErr != nil || result.newAPIError != nil {
			continue
		}
		if result.ttftMs > 0 {
			result.ttftMs += offset
		}
		response := parseDegradationResponse(result.responseBody)
		count = len(lmfpd.ParseNumbers(response.text))
		if !response.failed && count >= minimum && (response.completed || count >= challenge.ExpectedCount) {
			report("done", min(count, challenge.ExpectedCount), attempt)
			return lmfpd.Output{Text: response.text, ExpectedCount: challenge.ExpectedCount}, result
		}
	}
	report("failed", min(count, challenge.ExpectedCount), 2)
	return lmfpd.Output{}, result
}

// fingerprintStream counts the numbers of a reply while the relay writes it,
// reading the body again at most every 200 ms.
type fingerprintStream struct {
	mu       sync.Mutex
	body     []byte
	parsedAt time.Time
	count    int
	expected int
	report   func(count int)
}

func (s *fingerprintStream) observe(chunk []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.body = append(s.body, chunk...)
	if time.Since(s.parsedAt) < 200*time.Millisecond {
		return
	}
	s.parsedAt = time.Now()
	// Read complete lines only, and drop a trailing number that the next
	// chunk may extend (3 -> 355).
	end := bytes.LastIndexByte(s.body, '\n')
	if end < 0 {
		return
	}
	text := strings.TrimRight(parseDegradationResponse(s.body[:end]).text, "0123456789")
	count := min(len(lmfpd.ParseNumbers(text)), s.expected)
	if count > s.count {
		s.count = count
		s.report(count)
	}
}

// settle returns the last count reported. The relay has stopped writing once
// the test returns.
func (s *fingerprintStream) settle() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.count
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
	// gpt-6.1-sol shares the weights of gpt-6-astra and only reasons for
	// fewer rounds; Dubias lists both as gpt-6-astra ("gpt-6-astra/6.1-sol").
	if name == "gpt-6.1-sol" {
		name = "gpt-6-astra"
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
