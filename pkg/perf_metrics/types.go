package perfmetrics

import "sync/atomic"

type Store interface {
	Record(sample Sample)
	Query(params QueryParams) (QueryResult, error)
}

type Sample struct {
	Model        string
	Group        string
	LatencyMs    int64
	TtftMs       int64
	HasTtft      bool
	Success      bool
	OutputTokens int64
	GenerationMs int64
	CacheHit     bool
	CacheSample  bool
	CachedTokens int64
	InputTokens  int64
}

type QueryParams struct {
	Model string
	Group string
	Hours int
	// AllowedGroups restricts both the per-group results and the model summary;
	// nil allows every group.
	AllowedGroups []string
}

// Summary is the request-weighted aggregate over every bucket in the window.
type Summary struct {
	AvgLatencyMs int64   `json:"avg_latency_ms"`
	SuccessRate  float64 `json:"success_rate"`
	AvgTps       float64 `json:"avg_tps"`
}

type BucketPoint struct {
	Ts           int64   `json:"ts"`
	AvgTtftMs    int64   `json:"avg_ttft_ms"`
	AvgLatencyMs int64   `json:"avg_latency_ms"`
	SuccessRate  float64 `json:"success_rate"`
	AvgTps       float64 `json:"avg_tps"`
}

type GroupResult struct {
	Group        string        `json:"group"`
	AvgTtftMs    int64         `json:"avg_ttft_ms"`
	AvgLatencyMs int64         `json:"avg_latency_ms"`
	SuccessRate  float64       `json:"success_rate"`
	AvgTps       float64       `json:"avg_tps"`
	Series       []BucketPoint `json:"series"`
}

type StatusGroup struct {
	Group            string                   `json:"group"`
	Availability     float64                  `json:"availability"`
	AvgLatencyMs     int64                    `json:"avg_latency_ms"`
	AvgTtftMs        int64                    `json:"avg_ttft_ms"`
	CacheHitRate     float64                  `json:"cache_hit_rate"`
	CacheSampleCount int64                    `json:"cache_sample_count"`
	CacheInputTokens int64                    `json:"cache_input_tokens"`
	RequestCount     int64                    `json:"request_count"`
	Availability24   []float64                `json:"availability_24h"`
	History24        []StatusHistoryPoint     `json:"history_24h"`
	Beats            []StatusBeat             `json:"beats"`
	Degradation      []StatusDegradationModel `json:"degradation,omitempty"`
}

// StatusBeatCount is how many beats a status group returns, one per
// configured metrics bucket. The page shows as many of the newest beats as fit
// its width.
const StatusBeatCount = 240

// StatusBeat is one metrics bucket of the status strip; RequestCount is zero
// for buckets without data.
type StatusBeat struct {
	Ts           int64   `json:"ts"`
	RequestCount int64   `json:"request_count"`
	SuccessCount int64   `json:"success_count"`
	Availability float64 `json:"availability"`
	AvgTtftMs    int64   `json:"avg_ttft_ms"`
	ProbeFilled  bool    `json:"probe_filled"`
}

// StatusDegradationModel is one configured model/method/effort row of a status
// group. PassRate covers judged checks only; request errors are excluded.
type StatusDegradationModel struct {
	Method      string                   `json:"method"`
	Model       string                   `json:"model"`
	Effort      string                   `json:"effort"`
	PassRate    float64                  `json:"pass_rate"`
	JudgedCount int                      `json:"judged_count"`
	Checks      []StatusDegradationCheck `json:"checks"`
}

type StatusDegradationCheck struct {
	Ts        int64  `json:"ts"`
	Status    string `json:"status"`
	Answer    string `json:"answer"`
	LatencyMs int64  `json:"latency_ms"`
}

// StatusHistoryPoint is one metrics bucket of a status group. RequestCount is
// zero for buckets without data; ProbeFilled marks buckets built from
// degradation checks. AvgTps is zero when no request of the bucket reported
// output tokens.
type StatusHistoryPoint struct {
	Ts               int64   `json:"ts"`
	RequestCount     int64   `json:"request_count"`
	Availability     float64 `json:"availability"`
	ProbeFilled      bool    `json:"probe_filled"`
	AvgLatencyMs     int64   `json:"avg_latency_ms"`
	AvgTtftMs        int64   `json:"avg_ttft_ms"`
	TtftSampleCount  int64   `json:"ttft_sample_count"`
	AvgTps           float64 `json:"avg_tps"`
	CacheHitRate     float64 `json:"cache_hit_rate"`
	CacheSampleCount int64   `json:"cache_sample_count"`
	CacheInputTokens int64   `json:"cache_input_tokens"`
}

type StatusResult struct {
	// BucketSeconds is the configured metrics bucket length that every beat
	// and history point covers.
	BucketSeconds int64         `json:"bucket_seconds"`
	Groups        []StatusGroup `json:"groups"`
}

type QueryResult struct {
	ModelName    string        `json:"model_name"`
	SeriesSchema string        `json:"series_schema"`
	Summary      *Summary      `json:"summary"`
	Series       []BucketPoint `json:"series"`
	WindowStart  int64         `json:"window_start"`
	WindowEnd    int64         `json:"window_end"`
	Groups       []GroupResult `json:"groups"`
}

type SuccessRatePoint struct {
	Ts          int64   `json:"ts"`
	SuccessRate float64 `json:"success_rate"`
}

type ModelSummary struct {
	ModelName           string             `json:"model_name"`
	AvgLatencyMs        int64              `json:"avg_latency_ms"`
	SuccessRate         float64            `json:"success_rate"`
	AvgTps              float64            `json:"avg_tps"`
	RecentSuccessSeries []SuccessRatePoint `json:"recent_success_series,omitempty"`
	RequestCount        int64              `json:"-"`
}

type SummaryAllResult struct {
	Summary     *Summary       `json:"summary"`
	WindowStart int64          `json:"window_start"`
	WindowEnd   int64          `json:"window_end"`
	Models      []ModelSummary `json:"models"`
	// RecentSuccessSeries contains up to 24 nonempty hours from the last 7 days,
	// including requested models with no traffic in the summary window.
	RecentSuccessSeries map[string][]SuccessRatePoint `json:"recent_success_series,omitempty"`
}

type bucketKey struct {
	model    string
	group    string
	bucketTs int64
}

type counters struct {
	requestCount     int64
	successCount     int64
	totalLatencyMs   int64
	ttftSumMs        int64
	ttftCount        int64
	outputTokens     int64
	generationMs     int64
	cacheHitCount    int64
	cacheSampleCount int64
	cachedTokens     int64
	inputTokens      int64
}

type atomicBucket struct {
	requestCount     atomic.Int64
	successCount     atomic.Int64
	totalLatencyMs   atomic.Int64
	ttftSumMs        atomic.Int64
	ttftCount        atomic.Int64
	outputTokens     atomic.Int64
	generationMs     atomic.Int64
	cacheHitCount    atomic.Int64
	cacheSampleCount atomic.Int64
	cachedTokens     atomic.Int64
	inputTokens      atomic.Int64
}

func (b *atomicBucket) add(sample Sample) {
	b.requestCount.Add(1)
	if sample.Success {
		b.successCount.Add(1)
	}
	if sample.LatencyMs > 0 {
		b.totalLatencyMs.Add(sample.LatencyMs)
	}
	if sample.HasTtft && sample.TtftMs >= 0 {
		b.ttftSumMs.Add(sample.TtftMs)
		b.ttftCount.Add(1)
	}
	if sample.OutputTokens > 0 && sample.GenerationMs > 0 {
		b.outputTokens.Add(sample.OutputTokens)
		b.generationMs.Add(sample.GenerationMs)
	}
	if sample.CacheHit {
		b.cacheHitCount.Add(1)
	}
	if sample.CacheSample {
		b.cacheSampleCount.Add(1)
	}
	// Requests without any cached tokens stay out of the cache hit rate, so
	// only cache-hit requests contribute input tokens.
	if sample.InputTokens > 0 && sample.CachedTokens > 0 {
		inputTokens := sample.InputTokens
		if sample.CachedTokens > inputTokens {
			inputTokens = adjustedCacheInputTokens(inputTokens, sample.CachedTokens)
		}
		b.inputTokens.Add(inputTokens)
		b.cachedTokens.Add(sample.CachedTokens)
	}
}

func (b *atomicBucket) snapshot() counters {
	return counters{
		requestCount:     b.requestCount.Load(),
		successCount:     b.successCount.Load(),
		totalLatencyMs:   b.totalLatencyMs.Load(),
		ttftSumMs:        b.ttftSumMs.Load(),
		ttftCount:        b.ttftCount.Load(),
		outputTokens:     b.outputTokens.Load(),
		generationMs:     b.generationMs.Load(),
		cacheHitCount:    b.cacheHitCount.Load(),
		cacheSampleCount: b.cacheSampleCount.Load(),
		cachedTokens:     b.cachedTokens.Load(),
		inputTokens:      b.inputTokens.Load(),
	}
}

func (b *atomicBucket) drain() counters {
	return counters{
		requestCount:     b.requestCount.Swap(0),
		successCount:     b.successCount.Swap(0),
		totalLatencyMs:   b.totalLatencyMs.Swap(0),
		ttftSumMs:        b.ttftSumMs.Swap(0),
		ttftCount:        b.ttftCount.Swap(0),
		outputTokens:     b.outputTokens.Swap(0),
		generationMs:     b.generationMs.Swap(0),
		cacheHitCount:    b.cacheHitCount.Swap(0),
		cacheSampleCount: b.cacheSampleCount.Swap(0),
		cachedTokens:     b.cachedTokens.Swap(0),
		inputTokens:      b.inputTokens.Swap(0),
	}
}

func (b *atomicBucket) addCounters(c counters) {
	if c.requestCount != 0 {
		b.requestCount.Add(c.requestCount)
	}
	if c.successCount != 0 {
		b.successCount.Add(c.successCount)
	}
	if c.totalLatencyMs != 0 {
		b.totalLatencyMs.Add(c.totalLatencyMs)
	}
	if c.ttftSumMs != 0 {
		b.ttftSumMs.Add(c.ttftSumMs)
	}
	if c.ttftCount != 0 {
		b.ttftCount.Add(c.ttftCount)
	}
	if c.outputTokens != 0 {
		b.outputTokens.Add(c.outputTokens)
	}
	if c.generationMs != 0 {
		b.generationMs.Add(c.generationMs)
	}
	if c.cacheHitCount != 0 {
		b.cacheHitCount.Add(c.cacheHitCount)
	}
	if c.cacheSampleCount != 0 {
		b.cacheSampleCount.Add(c.cacheSampleCount)
	}
	if c.cachedTokens != 0 {
		b.cachedTokens.Add(c.cachedTokens)
	}
	if c.inputTokens != 0 {
		b.inputTokens.Add(c.inputTokens)
	}
}
