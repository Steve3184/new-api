package perfmetrics

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

const (
	DegradationCandy       = "candy"
	DegradationAstra       = "astra"
	DegradationFingerprint = "fingerprint"
	// DegradationAuto runs the Astra test on 6.3 Astra models, falling back to
	// a fingerprint when that check fails, and a fingerprint on other models.
	// Its history is kept under auto, whichever test decided a check.
	DegradationAuto = "auto"

	// StatusCheckDegradationProbeModel stores degradation check samples so the
	// status page can use them for hours without real requests.
	StatusCheckDegradationProbeModel             = "__status_check_degradation__"
	defaultStatusCheckDegradationIntervalMinutes = 60
	minStatusCheckDegradationIntervalMinutes     = 5
	maxStatusCheckDegradationIntervalMinutes     = 7 * 24 * 60
	maxStatusCheckDegradationModels              = 20
	statusCheckDegradationHistoryLimit           = StatusBeatCount
	statusCheckDegradationHistoryWindow          = 10 * 24 * time.Hour
	StatusCheckDegradationRetention              = 11 * 24 * time.Hour
)

// StatusCheckDegradationEfforts lists the accepted reasoning effort values.
// An empty effort leaves the upstream model default unchanged.
var StatusCheckDegradationEfforts = []string{"", "none", "minimal", "low", "medium", "high", "xhigh", "max"}

type StatusCheckDegradationModel struct {
	Model  string `json:"model"`
	Method string `json:"method"`
	Effort string `json:"effort"`
}

func IsAstraModel(name string) bool {
	return strings.Contains(strings.ToLower(name), "gpt-6.3-astra")
}

// Normalize applies the same defaults and restrictions to old settings and
// on-demand checks. Match the advertised name, before channel model mapping.
func (entry *StatusCheckDegradationModel) Normalize() error {
	entry.Model = strings.TrimSpace(entry.Model)
	entry.Method = strings.TrimSpace(entry.Method)
	entry.Effort = strings.TrimSpace(entry.Effort)
	if entry.Model == "" || len(entry.Model) > 255 {
		return fmt.Errorf("model names must be non-empty and at most 255 characters")
	}
	astra := IsAstraModel(entry.Model)
	if astra {
		entry.Effort = ""
	}
	switch entry.Method {
	case "":
		entry.Method = DegradationCandy
		if astra {
			entry.Method = DegradationAstra
		}
	case DegradationAstra:
		if !astra {
			return fmt.Errorf("Astra checks require a gpt-6.3-astra model")
		}
	case DegradationCandy, DegradationFingerprint, DegradationAuto:
	default:
		return fmt.Errorf("unsupported degradation check method %q", entry.Method)
	}
	if !slices.Contains(StatusCheckDegradationEfforts, entry.Effort) {
		return fmt.Errorf("effort %q for model %q is not supported", entry.Effort, entry.Model)
	}
	return nil
}

func (entry StatusCheckDegradationModel) Key(group string) model.StatusCheckDegradationKey {
	return model.StatusCheckDegradationKey{Group: group, Model: entry.Model, Method: entry.Method, Effort: entry.Effort}
}

type StatusCheckDegradationGroupConfig struct {
	Enabled         bool                          `json:"enabled"`
	IntervalMinutes int                           `json:"interval_minutes"`
	Models          []StatusCheckDegradationModel `json:"models"`
}

// StatusCheckDegradationConfig keeps per-group model degradation checks.
// Groups absent from this map never receive degradation checks.
type StatusCheckDegradationConfig struct {
	Groups map[string]StatusCheckDegradationGroupConfig `json:"groups"`
}

func ParseStatusCheckDegradationConfig(value string) (StatusCheckDegradationConfig, error) {
	config := StatusCheckDegradationConfig{Groups: map[string]StatusCheckDegradationGroupConfig{}}
	if strings.TrimSpace(value) == "" || strings.TrimSpace(value) == "null" {
		return config, nil
	}
	if err := common.UnmarshalJsonStr(value, &config); err != nil {
		return StatusCheckDegradationConfig{}, err
	}
	if len(config.Groups) > 100 {
		return StatusCheckDegradationConfig{}, fmt.Errorf("groups cannot exceed 100 entries")
	}
	normalizedGroups := make(map[string]StatusCheckDegradationGroupConfig, len(config.Groups))
	for group, groupConfig := range config.Groups {
		group = strings.TrimSpace(group)
		if group == "" || len(group) > 64 {
			return StatusCheckDegradationConfig{}, fmt.Errorf("group names must be non-empty and at most 64 characters")
		}
		if group == "auto" {
			return StatusCheckDegradationConfig{}, fmt.Errorf("automatic group selection cannot be checked")
		}
		if groupConfig.IntervalMinutes == 0 {
			groupConfig.IntervalMinutes = defaultStatusCheckDegradationIntervalMinutes
		}
		if groupConfig.IntervalMinutes < minStatusCheckDegradationIntervalMinutes || groupConfig.IntervalMinutes > maxStatusCheckDegradationIntervalMinutes {
			return StatusCheckDegradationConfig{}, fmt.Errorf("interval_minutes for group %q must be between %d and %d", group, minStatusCheckDegradationIntervalMinutes, maxStatusCheckDegradationIntervalMinutes)
		}
		if len(groupConfig.Models) > maxStatusCheckDegradationModels {
			return StatusCheckDegradationConfig{}, fmt.Errorf("models for group %q cannot exceed %d entries", group, maxStatusCheckDegradationModels)
		}
		models := make([]StatusCheckDegradationModel, 0, len(groupConfig.Models))
		for _, entry := range groupConfig.Models {
			if err := entry.Normalize(); err != nil {
				return StatusCheckDegradationConfig{}, fmt.Errorf("group %q: %w", group, err)
			}
			if slices.Contains(models, entry) {
				continue
			}
			models = append(models, entry)
		}
		groupConfig.Models = models
		normalizedGroups[group] = groupConfig
	}
	config.Groups = normalizedGroups
	return config, nil
}

func GetStatusCheckDegradationConfig() StatusCheckDegradationConfig {
	config, err := ParseStatusCheckDegradationConfig(common.StatusCheckDegradationMode)
	if err != nil {
		return StatusCheckDegradationConfig{Groups: map[string]StatusCheckDegradationGroupConfig{}}
	}
	return config
}

// EnabledGroup returns the group's configuration when checks are enabled and
// at least one model is configured.
func (config StatusCheckDegradationConfig) EnabledGroup(group string) (StatusCheckDegradationGroupConfig, bool) {
	groupConfig, ok := config.Groups[strings.TrimSpace(group)]
	return groupConfig, ok && groupConfig.Enabled && len(groupConfig.Models) > 0
}

// isStatusCheckProbeModel reports whether samples of modelName come from
// status-page active checks rather than real model traffic.
func isStatusCheckProbeModel(modelName string) bool {
	return modelName == StatusCheckProbeModel || modelName == StatusCheckDegradationProbeModel
}

// RecordStatusCheckDegradationProbe records one degradation check request.
// A wrong answer is still a successful request; only request failures count
// against availability.
func RecordStatusCheckDegradationProbe(group string, latencyMs int64, ttftMs int64, success bool) {
	Record(Sample{
		Model:     StatusCheckDegradationProbeModel,
		Group:     group,
		LatencyMs: latencyMs,
		TtftMs:    ttftMs,
		HasTtft:   ttftMs > 0,
		Success:   success,
	})
}

// AttachStatusCheckDegradation adds the configured degradation rows and their
// recent checks to each visible status group.
func AttachStatusCheckDegradation(result *StatusResult, hours int) error {
	config := GetStatusCheckDegradationConfig()
	groupNames := make([]string, 0, len(result.Groups))
	for _, group := range result.Groups {
		if _, enabled := config.EnabledGroup(group.Group); enabled {
			groupNames = append(groupNames, group.Group)
		}
	}
	if len(groupNames) == 0 {
		return nil
	}
	if hours <= 0 {
		hours = 24
	}
	hours = min(hours, 24*30)
	// Checks reach back further than the summary window so wide rows fill up;
	// the pass rate covers only the requested summary window.
	summarySince := time.Now().Add(-time.Duration(hours) * time.Hour).Unix()
	since := min(summarySince, time.Now().Add(-statusCheckDegradationHistoryWindow).Unix())
	rows, err := model.GetStatusCheckDegradationResultsSince(groupNames, since)
	if err != nil {
		return err
	}
	checksByKey := make(map[model.StatusCheckDegradationKey][]StatusDegradationCheck)
	for _, row := range rows {
		key := model.StatusCheckDegradationKey{Group: row.Group, Model: row.Model, Method: row.Method, Effort: row.Effort}
		checksByKey[key] = append(checksByKey[key], StatusDegradationCheck{
			Ts:        row.CheckedAt,
			Status:    row.Status,
			Answer:    row.Answer,
			LatencyMs: row.LatencyMs,
		})
	}
	for i := range result.Groups {
		groupConfig, enabled := config.EnabledGroup(result.Groups[i].Group)
		if !enabled {
			continue
		}
		items := make([]StatusDegradationModel, 0, len(groupConfig.Models))
		for _, entry := range groupConfig.Models {
			checks := checksByKey[entry.Key(result.Groups[i].Group)]
			recentChecks := checks[max(0, len(checks)-statusCheckDegradationHistoryLimit):]
			if recentChecks == nil {
				// A model not checked yet still sends a list; the status page iterates it.
				recentChecks = []StatusDegradationCheck{}
			}
			item := StatusDegradationModel{
				Model:  entry.Model,
				Method: entry.Method,
				Effort: entry.Effort,
				Checks: recentChecks,
			}
			judged := 0
			passed := 0
			for _, check := range checks {
				if check.Ts < summarySince {
					continue
				}
				switch check.Status {
				case model.StatusCheckDegradationPassed:
					judged++
					passed++
				case model.StatusCheckDegradationDegraded:
					judged++
				}
			}
			if judged > 0 {
				item.PassRate = float64(passed) * 100 / float64(judged)
			}
			item.JudgedCount = judged
			items = append(items, item)
		}
		result.Groups[i].Degradation = items
	}
	return nil
}
