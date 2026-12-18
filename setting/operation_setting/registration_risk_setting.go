package operation_setting

import (
	"maps"
	"strconv"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
)

const RegistrationRiskOptionPrefix = "registration_risk."

// Registration risk modes. Observe records every assessment but pays bonuses
// as before, so thresholds can be tuned before they take effect.
const (
	RegistrationRiskModeOff     = "off"
	RegistrationRiskModeObserve = "observe"
	RegistrationRiskModeEnforce = "enforce"
)

// Registration risk signals. Each one adds its weight (0-100) to the score;
// ip_abuse scales its weight by the AbuseIPDB confidence score.
const (
	RiskSignalIPHosting      = "ip_hosting"
	RiskSignalIPTor          = "ip_tor"
	RiskSignalIPAbuse        = "ip_abuse"
	RiskSignalIPReuse        = "ip_reuse"
	RiskSignalSubnetBurst    = "subnet_burst"
	RiskSignalGlobalBurst    = "global_burst"
	RiskSignalUAAutomation   = "ua_automation"
	RiskSignalBrowserHeaders = "browser_headers"
	RiskSignalInviterNetwork = "inviter_network"
	RiskSignalInviterHeld    = "inviter_held"
	RiskSignalLookupFailed   = "lookup_failed"
)

var defaultRegistrationRiskWeights = map[string]int{
	RiskSignalIPHosting:      40,
	RiskSignalIPTor:          60,
	RiskSignalIPAbuse:        40,
	RiskSignalIPReuse:        30,
	RiskSignalSubnetBurst:    30,
	RiskSignalGlobalBurst:    20,
	RiskSignalUAAutomation:   40,
	RiskSignalBrowserHeaders: 20,
	RiskSignalInviterNetwork: 30,
	RiskSignalInviterHeld:    50,
	RiskSignalLookupFailed:   0,
}

const defaultHostingASNs = `AS45102 # Alibaba Cloud
AS37963 # Alibaba Cloud (CN)
AS16509 # Amazon AWS
AS14618 # Amazon AWS
AS8075 # Microsoft Azure
AS396982 # Google Cloud
AS14061 # DigitalOcean
AS16276 # OVH
AS24940 # Hetzner
AS20473 # Vultr
AS63949 # Akamai / Linode
AS31898 # Oracle Cloud
AS132203 # Tencent Cloud
AS45090 # Tencent Cloud (CN)
AS55990 # Huawei Cloud
AS136907 # Huawei Cloud
AS135377 # UCloud
AS51167 # Contabo
AS9009 # M247
AS60068 # Datacamp / CDN77
AS212238 # Datacamp / CDN77
AS36352 # ColoCrossing
AS53667 # FranTech / BuyVM
AS8100 # QuadraNet
AS35916 # Multacom
AS3223 # Voxility
AS13335 # Cloudflare (WARP)`

type RegistrationRiskSetting struct {
	Mode            string `json:"mode"`
	RewardThreshold int    `json:"reward_threshold"`
	BlockThreshold  int    `json:"block_threshold"`
	AbuseIPDBAPIKey string `json:"abuseipdb_api_key"`
	ASNDatabasePath string `json:"asn_mmdb_path"`
	// IP2LocationDownloadSecret is the IP2Location download token. With it
	// set and no ASN path configured, the server downloads and refreshes the
	// IP2Location ASN LITE database itself.
	IP2LocationDownloadSecret string `json:"ip2location_download_secret"`
	IP2LocationUpdateDays     int    `json:"ip2location_update_days"`
	HostingASNs               string `json:"hosting_asns"`
	Weights                   string `json:"weights"`
	IPWindowHours             int    `json:"ip_window_hours"`
	SubnetMax                 int    `json:"subnet_max"`
	GlobalHourlyMax           int    `json:"global_hourly_max"`
	InviterWindowHours        int    `json:"inviter_window_hours"`
	InviterRiskyInvitees      int    `json:"inviter_risky_invitees"`
}

type registrationRiskConfig struct {
	mu    sync.RWMutex
	value RegistrationRiskSetting
}

var registrationRiskSettings = registrationRiskConfig{value: RegistrationRiskSetting{
	Mode:                  RegistrationRiskModeOff,
	RewardThreshold:       50,
	HostingASNs:           defaultHostingASNs,
	IP2LocationUpdateDays: 7,
	IPWindowHours:         168,
	SubnetMax:             3,
	InviterWindowHours:    168,
	InviterRiskyInvitees:  3,
}}

func init() { config.GlobalConfig.Register("registration_risk", &registrationRiskSettings) }

func GetRegistrationRiskSetting() RegistrationRiskSetting {
	registrationRiskSettings.mu.RLock()
	defer registrationRiskSettings.mu.RUnlock()
	return registrationRiskSettings.value
}

func (s *registrationRiskConfig) ExportConfigMap() (map[string]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return config.ConfigToMap(s.value)
}

func (s *registrationRiskConfig) UpdateConfigMap(values map[string]string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, value := range values {
		if err := ValidateRegistrationRiskOption(key, value); err != nil {
			return err
		}
	}
	next := s.value
	if err := config.UpdateConfigFromMap(&next, values); err != nil {
		return err
	}
	s.value = next
	return nil
}

// ValidateRegistrationRiskOption checks one registration_risk.* value; key is
// given without the prefix.
func ValidateRegistrationRiskOption(key, value string) error {
	invalid := common.NewMessage("Invalid registration risk setting {{key}}", map[string]any{"key": key})
	switch key {
	case "mode":
		if value != RegistrationRiskModeOff && value != RegistrationRiskModeObserve && value != RegistrationRiskModeEnforce {
			return invalid
		}
	case "reward_threshold":
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 100 {
			return invalid
		}
	case "block_threshold":
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 || n > 100 {
			return invalid
		}
	case "ip_window_hours", "inviter_window_hours":
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 8760 {
			return invalid
		}
	case "subnet_max", "global_hourly_max", "inviter_risky_invitees":
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 || n > 100000 {
			return invalid
		}
	case "abuseipdb_api_key", "asn_mmdb_path":
		if len(value) > 1024 || strings.ContainsAny(value, "\r\n") {
			return invalid
		}
	case "ip2location_download_secret":
		if len(value) > 256 {
			return invalid
		}
		for _, char := range value {
			if !(char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9') {
				return invalid
			}
		}
	case "ip2location_update_days":
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 90 {
			return invalid
		}
	case "hosting_asns":
		if len(value) > 65536 {
			return invalid
		}
		if _, err := ParseHostingASNs(value); err != nil {
			return err
		}
	case "weights":
		if _, err := ParseRegistrationRiskWeights(value); err != nil {
			return err
		}
	default:
		return invalid
	}
	return nil
}

// ParseHostingASNs reads one ASN per line or comma, with an optional "AS"
// prefix; anything after "#" is a comment.
func ParseHostingASNs(value string) (map[uint32]struct{}, error) {
	asns := make(map[uint32]struct{})
	for line := range strings.SplitSeq(value, "\n") {
		line, _, _ = strings.Cut(line, "#")
		for token := range strings.SplitSeq(line, ",") {
			token = strings.TrimSpace(token)
			if token == "" {
				continue
			}
			if len(token) > 2 && strings.EqualFold(token[:2], "AS") {
				token = token[2:]
			}
			asn, err := strconv.ParseUint(token, 10, 32)
			if err != nil || asn == 0 {
				return nil, common.NewMessage("Invalid ASN {{asn}}", map[string]any{"asn": token})
			}
			asns[uint32(asn)] = struct{}{}
		}
	}
	return asns, nil
}

// ParseRegistrationRiskWeights merges configured weights over the defaults.
// An empty value (the default setting) keeps every default.
func ParseRegistrationRiskWeights(value string) (map[string]int, error) {
	weights := make(map[string]int, len(defaultRegistrationRiskWeights))
	maps.Copy(weights, defaultRegistrationRiskWeights)
	if strings.TrimSpace(value) == "" {
		return weights, nil
	}
	var configured map[string]int
	if len(value) > 4096 || common.UnmarshalJsonStr(value, &configured) != nil {
		return nil, common.NewMessage("Risk weights must be a JSON object of signal names to points")
	}
	for signal, weight := range configured {
		if _, ok := defaultRegistrationRiskWeights[signal]; !ok || weight < 0 || weight > 100 {
			return nil, common.NewMessage("Risk weights must be a JSON object of signal names to points")
		}
		weights[signal] = weight
	}
	return weights, nil
}
