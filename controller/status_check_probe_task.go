package controller

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	perfmetrics "github.com/QuantumNous/new-api/pkg/perf_metrics"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/bytedance/gopkg/util/gopool"
)

type statusCheckProbeTaskSummary struct {
	Initialized    int `json:"initialized"`
	SkippedRecent  int `json:"skipped_recent"`
	SkippedBackoff int `json:"skipped_backoff"`
	NoChannel      int `json:"no_channel"`
	Tested         int `json:"tested"`
	Succeeded      int `json:"succeeded"`
	Failed         int `json:"failed"`
}

// statusCheckProbeOutcome is what one group's probe came to. tested is false
// when no channel could serve the probe.
type statusCheckProbeOutcome struct {
	tested  bool
	success bool
	err     error
}

const (
	// statusCheckProbeRunSpacing is the soonest one run follows another: the
	// handler interval plus the scheduler and runner wake-ups.
	statusCheckProbeRunSpacing = 90 * time.Second
	// statusCheckProbeConcurrency bounds how many groups are probed at once.
	statusCheckProbeConcurrency = 8
)

var runStatusCheckProbeChannelTest = testChannel

// statusCheckProbeLastRunAt is when this instance last started a run.
var statusCheckProbeLastRunAt atomic.Int64

// runStatusCheckProbeTask performs at most one no-charge channel test for each
// explicitly configured group. A real relay request resets that group's probe
// streak; otherwise MaxConsecutiveProbes bounds the recurring spend, unless the
// group runs continuous monitoring. Due groups are probed side by side, so a
// slow or failing group never delays the others.
func runStatusCheckProbeTask(ctx context.Context) (statusCheckProbeTaskSummary, error) {
	summary := statusCheckProbeTaskSummary{}
	groups := statusCheckFlexibleProbeGroups()
	if len(groups) == 0 {
		return summary, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}

	groupNames := make([]string, 0, len(groups))
	for _, probeGroup := range groups {
		groupNames = append(groupNames, probeGroup.Group)
	}
	states, err := model.GetStatusCheckProbeStates(groupNames)
	if err != nil {
		return summary, err
	}
	now := time.Now().Unix()
	// A group gets one look per run. Waiting until its idle window has fully
	// passed would therefore probe it a run late every time, and a status
	// bucket as long as the window would regularly stay empty. So a group is
	// probed as soon as the next run would come too late, judged by how long
	// this run took to come around. After another instance's turn that
	// estimate is too long and errs towards probing one run early.
	runSpacing := int64(statusCheckProbeRunSpacing.Seconds())
	if previousRunAt := statusCheckProbeLastRunAt.Swap(now); previousRunAt > 0 {
		runSpacing = max(runSpacing, now-previousRunAt)
	}

	var probes sync.WaitGroup
	outcomes := make(chan statusCheckProbeOutcome, len(groups))
	slots := make(chan struct{}, statusCheckProbeConcurrency)
	testUserID := 0
	for _, probeGroup := range groups {
		group := probeGroup.Group
		if err = ctx.Err(); err != nil {
			break
		}
		state, exists := states[group]
		if !exists {
			if err = model.InitializeStatusCheckProbeState(group, now); err != nil {
				break
			}
			summary.Initialized++
			continue
		}

		lastPassiveAt := perfmetrics.LatestStatusCheckPassiveActivity(group, state.LastPassiveAt)
		if lastPassiveAt > state.LastPassiveAt {
			if err = model.TouchStatusCheckProbePassiveActivity(group, lastPassiveAt); err != nil {
				break
			}
			state.LastPassiveAt = lastPassiveAt
		}
		lastActivityAt := max(state.LastProbeAt, lastPassiveAt)
		if now-lastActivityAt+runSpacing < int64(probeGroup.Config.IdleMinutes)*60 {
			summary.SkippedRecent++
			continue
		}

		consecutiveProbes := state.ConsecutiveProbeCount
		if lastPassiveAt > state.LastProbeAt {
			consecutiveProbes = 0
		}
		if !probeGroup.Config.Continuous() && consecutiveProbes >= probeGroup.Config.MaxConsecutiveProbes {
			summary.SkippedBackoff++
			continue
		}

		if testUserID == 0 {
			if testUserID, err = resolveChannelTestUserID(nil); err != nil {
				break
			}
		}
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
		}
		if err = ctx.Err(); err != nil {
			break
		}
		probes.Add(1)
		gopool.Go(func() {
			defer probes.Done()
			defer func() { <-slots }()
			outcomes <- probeStatusCheckGroup(ctx, probeGroup, testUserID)
		})
	}
	probes.Wait()
	close(outcomes)

	for outcome := range outcomes {
		if outcome.err != nil {
			if err == nil {
				err = outcome.err
			}
			continue
		}
		switch {
		case !outcome.tested:
			summary.NoChannel++
		case outcome.success:
			summary.Tested++
			summary.Succeeded++
		default:
			summary.Tested++
			summary.Failed++
		}
	}
	return summary, err
}

// probeStatusCheckGroup runs one group's probe chain and records its outcome.
// The idle window restarts when the probe starts, so a long probe does not
// push back the next one. A group that no channel can serve is recorded as
// down, because a request to it fails the same way; leaving its bucket empty
// would show an outage as a group without requests.
func probeStatusCheckGroup(ctx context.Context, probeGroup statusCheckFlexibleProbeGroup, testUserID int) statusCheckProbeOutcome {
	startedAt := time.Now()
	result, _, tested, err := runStatusCheckProbeChain(probeGroup.Group, probeGroup.Config.Model, func(channel *model.Channel) testResult {
		return runStatusCheckProbeChannelTest(ctx, channel, testUserID, probeGroup.Config.Model, "", shouldUseStreamForAutomaticChannelTest(channel))
	})
	if err != nil {
		return statusCheckProbeOutcome{err: err}
	}
	success := tested && result.localErr == nil && result.newAPIError == nil
	latencyMs := int64(0)
	if tested {
		latencyMs = time.Since(startedAt).Milliseconds()
	}
	perfmetrics.RecordStatusCheckProbe(probeGroup.Group, latencyMs, success)
	err = model.RecordStatusCheckProbeResult(probeGroup.Group, startedAt.Unix())
	return statusCheckProbeOutcome{tested: tested, success: success, err: err}
}

// runStatusCheckProbeChain tests channels the way a relay request retries
// inside one group: one channel per priority tier, highest priority first, up
// to the group's retry limit, stopping at the first success. Only the last
// attempt decides the outcome, so failures a lower-priority channel recovers
// from never count against availability. With a model, channels are picked
// like relay routing for that model; without one, the first channel of each
// tier runs its own test model. tested is false when no channel can serve the
// probe. lastStartedAt is when the deciding attempt began.
func runStatusCheckProbeChain(group string, modelName string, test func(*model.Channel) testResult) (result testResult, lastStartedAt time.Time, tested bool, err error) {
	attempts := ratio_setting.GetGroupRetryTimes(group, common.RetryTimes) + 1
	var tiers []*model.Channel
	if modelName == "" {
		tiers, err = model.GetEnabledChannelsForStatusCheckProbe(group)
		if err != nil {
			return testResult{}, time.Time{}, false, err
		}
	}
	for retry := range max(attempts, 1) {
		var channel *model.Channel
		if modelName == "" {
			if retry >= len(tiers) {
				break
			}
			channel = tiers[retry]
		} else {
			channel, err = model.GetRandomSatisfiedChannel(group, modelName, retry, nil)
			if err != nil || channel == nil {
				// A missing channel after an attempt keeps that attempt's
				// outcome; before any attempt the group cannot be probed.
				return result, lastStartedAt, tested, nil
			}
		}
		lastStartedAt = time.Now()
		result = test(channel)
		tested = true
		if result.localErr == nil && result.newAPIError == nil {
			break
		}
	}
	return result, lastStartedAt, tested, nil
}
