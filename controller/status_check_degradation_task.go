package controller

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	perfmetrics "github.com/QuantumNous/new-api/pkg/perf_metrics"
	"github.com/QuantumNous/new-api/relaykit/dto"

	"github.com/bytedance/gopkg/util/gopool"
	"github.com/samber/lo"
	"github.com/tidwall/gjson"
)

// statusCheckCandyPrompt is a reasoning question whose correct answer is 21.
// Models served below their advertised capability usually answer 29. The
// trailing instruction keeps the visible output to a single number.
const statusCheckCandyPrompt = `在一个黑色的袋子里装有三种口味的糖果，每种糖果有两种不同形状（圆形和五角星形，靠手感可以分辨），数量如下：
苹果味：圆形 7 个，五角星形 7 个
桃子味：圆形 9 个，五角星形 6 个
西瓜味：圆形 8 个，五角星形 4 个
参赛者只能凭形状触感决定摸出的糖果总数，那么，最少取出多少个糖果，才能在最坏情况下必然保证手中同时拥有不同形状的苹果味和桃子味糖果（即拥有‘圆形苹果+星形桃子’或‘圆形桃子+星形苹果’）？
只输出最终答案的阿拉伯数字，不要输出任何解释。`

const statusCheckCandyExpectedAnswer = "21"

type statusCheckDegradationTaskSummary struct {
	SkippedRecent    int `json:"skipped_recent"`
	SkippedNoChannel int `json:"skipped_no_channel"`
	Passed           int `json:"passed"`
	Degraded         int `json:"degraded"`
	Failed           int `json:"failed"`
}

var runStatusCheckDegradationChannelTest = testChannelWithKey

var statusCheckAnswerNumberPattern = regexp.MustCompile(`\d+`)

// statusCheckDegradationOutcome is what one check came to: the status of the
// stored result, or noChannel when no channel could serve the model.
type statusCheckDegradationOutcome struct {
	status    string
	noChannel bool
	err       error
}

// runStatusCheckDegradationTask asks each configured group/model/effort the
// candy question at most once per configured interval. All due checks run at
// once, so a slow model does not make the others wait their turn.
func runStatusCheckDegradationTask(ctx context.Context) (statusCheckDegradationTaskSummary, error) {
	summary := statusCheckDegradationTaskSummary{}
	config := perfmetrics.GetStatusCheckDegradationConfig()
	groups := make([]string, 0)
	for _, group := range statusCheckExplicitProbeGroups() {
		if _, enabled := config.EnabledGroup(group); enabled {
			groups = append(groups, group)
		}
	}
	if len(groups) == 0 {
		return summary, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	lastCheckedAt, err := model.GetStatusCheckDegradationLastCheckedAt(groups)
	if err != nil {
		return summary, err
	}

	var due []model.StatusCheckDegradationKey
	for _, group := range groups {
		groupConfig, _ := config.EnabledGroup(group)
		for _, entry := range groupConfig.Models {
			key := model.StatusCheckDegradationKey{Group: group, Model: entry.Model, Effort: entry.Effort}
			if time.Now().Unix()-lastCheckedAt[key] < int64(groupConfig.IntervalMinutes)*60 {
				summary.SkippedRecent++
				continue
			}
			due = append(due, key)
		}
	}

	if err = ctx.Err(); err != nil {
		return summary, err
	}

	testUserID := 0
	if len(due) > 0 {
		if testUserID, err = resolveChannelTestUserID(nil); err != nil {
			return summary, err
		}
	}
	var checks sync.WaitGroup
	outcomes := make(chan statusCheckDegradationOutcome, len(due))
	for _, key := range due {
		checks.Add(1)
		gopool.Go(func() {
			defer checks.Done()
			outcomes <- checkStatusCheckDegradation(ctx, key, testUserID)
		})
	}
	checks.Wait()
	close(outcomes)

	for outcome := range outcomes {
		switch {
		case outcome.err != nil:
			if err == nil {
				err = outcome.err
			}
		case outcome.noChannel:
			summary.SkippedNoChannel++
		case outcome.status == model.StatusCheckDegradationPassed:
			summary.Passed++
		case outcome.status == model.StatusCheckDegradationDegraded:
			summary.Degraded++
		default:
			summary.Failed++
		}
	}
	if err != nil {
		return summary, err
	}

	if err := model.DeleteStatusCheckDegradationResultsBefore(time.Now().Add(-perfmetrics.StatusCheckDegradationRetention).Unix()); err != nil {
		common.SysError(common.LogText("failed to prune status check degradation results: %v", err))
	}
	return summary, nil
}

// checkStatusCheckDegradation asks one group/model/effort the candy question
// and stores the result. A model no channel can serve is stored as a failed
// check, which keeps the interval in force instead of retrying every minute.
func checkStatusCheckDegradation(ctx context.Context, key model.StatusCheckDegradationKey, testUserID int) statusCheckDegradationOutcome {
	record := model.StatusCheckDegradationResult{
		Group:  key.Group,
		Model:  key.Model,
		Effort: key.Effort,
		Status: model.StatusCheckDegradationError,
	}

	// Streaming yields a real time-to-first-token, which fills the status
	// page for buckets without real requests.
	startedAt := time.Now()
	result, lastStartedAt, tested, err := runStatusCheckProbeChain(key.Group, key.Model, func(channel *model.Channel) testResult {
		endpointType, request := buildStatusCheckCandyRequest(channel, key.Model, key.Effort)
		return runStatusCheckDegradationChannelTest(ctx, channel, testUserID, key.Model, endpointType, true, -1, request)
	})
	if err != nil {
		return statusCheckDegradationOutcome{err: err}
	}
	if !tested {
		record.CheckedAt = time.Now().Unix()
		return statusCheckDegradationOutcome{noChannel: true, err: model.CreateStatusCheckDegradationResult(&record)}
	}
	record.LatencyMs = time.Since(startedAt).Milliseconds()
	record.CheckedAt = time.Now().Unix()
	requestSucceeded := result.localErr == nil && result.newAPIError == nil
	// Like relay metrics, the first token is measured from the start of the
	// whole check, including attempts on higher-priority channels.
	ttftMs := int64(0)
	if result.ttftMs > 0 {
		ttftMs = lastStartedAt.Sub(startedAt).Milliseconds() + result.ttftMs
	}
	perfmetrics.RecordStatusCheckDegradationProbe(key.Group, record.LatencyMs, ttftMs, requestSucceeded)
	if requestSucceeded {
		record.Status, record.Answer = judgeStatusCheckCandyAnswer(extractTestResponseText(result.responseBody))
	}
	return statusCheckDegradationOutcome{status: record.Status, err: model.CreateStatusCheckDegradationResult(&record)}
}

// buildStatusCheckCandyRequest builds the smallest streamed request that
// carries the candy question and the requested reasoning effort. Responses-only channels
// receive a Responses request; all others use chat completions so adaptors
// convert the effort to their native thinking controls.
func buildStatusCheckCandyRequest(channel *model.Channel, modelName string, effort string) (string, dto.Request) {
	endpointType := normalizeChannelTestEndpoint(channel, "")
	if endpointType == string(constant.EndpointTypeOpenAIResponse) || strings.Contains(strings.ToLower(modelName), "codex") {
		input, _ := common.Marshal([]map[string]string{{"role": "user", "content": statusCheckCandyPrompt}})
		request := &dto.OpenAIResponsesRequest{
			Model:  modelName,
			Input:  json.RawMessage(input),
			Stream: lo.ToPtr(true),
		}
		if effort != "" {
			request.Reasoning = &dto.Reasoning{Effort: effort}
		}
		return string(constant.EndpointTypeOpenAIResponse), request
	}
	request := &dto.GeneralOpenAIRequest{
		Model:           modelName,
		Stream:          lo.ToPtr(true),
		Messages:        []dto.Message{{Role: "user", Content: statusCheckCandyPrompt}},
		ReasoningEffort: effort,
		StreamOptions:   &dto.StreamOptions{IncludeUsage: true},
	}
	return string(constant.EndpointTypeOpenAI), request
}

// extractTestResponseText returns the visible answer text of a chat
// completions or Responses body, streamed or not. Reasoning text is ignored.
func extractTestResponseText(body []byte) string {
	trimmed := strings.TrimSpace(string(body))
	payloads := []string{trimmed}
	if !strings.HasPrefix(trimmed, "{") {
		payloads = payloads[:0]
		for line := range strings.SplitSeq(trimmed, "\n") {
			payload, ok := strings.CutPrefix(strings.TrimSpace(line), "data:")
			payload = strings.TrimSpace(payload)
			if !ok || payload == "" || payload == "[DONE]" {
				continue
			}
			payloads = append(payloads, payload)
		}
	}

	var text strings.Builder
	completedText := ""
	for _, payload := range payloads {
		parsed := gjson.Parse(payload)
		for _, choice := range parsed.Get("choices").Array() {
			text.WriteString(choice.Get("message.content").String())
			text.WriteString(choice.Get("delta.content").String())
		}
		switch parsed.Get("type").String() {
		case "response.output_text.delta":
			text.WriteString(parsed.Get("delta").String())
		case "response.completed":
			completedText = responsesOutputText(parsed.Get("response.output"))
		}
		if parsed.Get("object").String() == "response" {
			text.WriteString(responsesOutputText(parsed.Get("output")))
		}
	}
	if text.Len() == 0 {
		return completedText
	}
	return text.String()
}

func responsesOutputText(output gjson.Result) string {
	var text strings.Builder
	for _, item := range output.Array() {
		if item.Get("type").String() != "message" {
			continue
		}
		for _, content := range item.Get("content").Array() {
			if content.Get("type").String() == "output_text" {
				text.WriteString(content.Get("text").String())
			}
		}
	}
	return text.String()
}

// judgeStatusCheckCandyAnswer compares the last number of the visible answer
// with the expected answer. An empty answer is a failed check, not a
// degradation, because the model may have spent its output on reasoning.
func judgeStatusCheckCandyAnswer(text string) (string, string) {
	if index := strings.LastIndex(text, "</think>"); index >= 0 {
		text = text[index+len("</think>"):]
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return model.StatusCheckDegradationError, ""
	}
	numbers := statusCheckAnswerNumberPattern.FindAllString(text, -1)
	if len(numbers) == 0 {
		answer := []rune(text)
		return model.StatusCheckDegradationDegraded, string(answer[:min(len(answer), 16)])
	}
	answer := numbers[len(numbers)-1]
	if answer == statusCheckCandyExpectedAnswer {
		return model.StatusCheckDegradationPassed, answer
	}
	return model.StatusCheckDegradationDegraded, answer
}
