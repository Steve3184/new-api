package service

import (
	"context"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/asndb"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
)

const (
	registrationRiskLookupTimeout = 3 * time.Second
	// inviterNetworkLookback is how far back the inviter's session IPs are compared.
	inviterNetworkLookback = 30 * 24 * 3600
)

// automationUserAgentMarkers are substrings of HTTP libraries and headless
// browsers; real sign-ups come from a browser loading the console.
var automationUserAgentMarkers = []string{
	"headless", "python", "curl/", "wget/", "go-http-client", "okhttp", "java/", "node-fetch",
	"axios/", "aiohttp", "httpx", "scrapy", "libwww", "phantomjs", "selenium", "playwright", "puppeteer",
}

type RegistrationRiskInput struct {
	Method    string
	InviterID int
}

// riskScorer collects the signals of one assessment, using the configured
// weight of each signal.
type riskScorer struct {
	weights map[string]int
	signals []model.RiskSignal
}

func (s *riskScorer) add(code, detail string) {
	s.addPoints(code, s.weights[code], detail)
}

func (s *riskScorer) addPoints(code string, points int, detail string) {
	if points <= 0 {
		return
	}
	s.signals = append(s.signals, model.RiskSignal{Code: code, Points: points, Detail: detail})
}

// AssessRegistration scores the environment of a sign-up request. It returns
// nil when registration risk control is off. Lookups that fail only add the
// lookup_failed signal; they never stop a registration on their own.
func AssessRegistration(c *gin.Context, input RegistrationRiskInput) *model.RegistrationRisk {
	setting := operation_setting.GetRegistrationRiskSetting()
	if setting.Mode != operation_setting.RegistrationRiskModeObserve && setting.Mode != operation_setting.RegistrationRiskModeEnforce {
		return nil
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), registrationRiskLookupTimeout)
	defer cancel()
	risk := &model.RegistrationRisk{
		Mode:      setting.Mode,
		Method:    input.Method,
		InviterId: input.InviterID,
		Ip:        c.ClientIP(),
		UserAgent: truncateText(c.Request.UserAgent(), 512),
	}
	assessRegistrationRisk(ctx, setting, risk, c.Request.Header)
	return risk
}

// PreviewRegistrationIP scores an IP address the way a sign-up from it would
// be scored, without request headers or an inviter. It works in every mode
// so an operator can tune the settings before enforcing them.
func PreviewRegistrationIP(ctx context.Context, ip string) (*model.RegistrationRisk, []model.RiskSignal) {
	setting := operation_setting.GetRegistrationRiskSetting()
	ctx, cancel := context.WithTimeout(ctx, registrationRiskLookupTimeout)
	defer cancel()
	risk := &model.RegistrationRisk{Mode: setting.Mode, Method: "preview", Ip: ip}
	signals := assessRegistrationRisk(ctx, setting, risk, nil)
	return risk, signals
}

func assessRegistrationRisk(ctx context.Context, setting operation_setting.RegistrationRiskSetting, risk *model.RegistrationRisk, header http.Header) []model.RiskSignal {
	weights, err := operation_setting.ParseRegistrationRiskWeights(setting.Weights)
	if err != nil {
		weights, _ = operation_setting.ParseRegistrationRiskWeights("")
	}
	scorer := &riskScorer{weights: weights, signals: []model.RiskSignal{}}
	now := common.GetTimestamp()
	risk.CreatedAt = now
	risk.Subnet = RegistrationSubnet(risk.Ip)

	scorer.scoreIP(ctx, setting, risk)
	if header != nil {
		if detail := automationUserAgent(header.Get("User-Agent")); detail != "" {
			scorer.add(operation_setting.RiskSignalUAAutomation, detail)
		}
		if detail := missingBrowserHeaders(header); detail != "" {
			scorer.add(operation_setting.RiskSignalBrowserHeaders, detail)
		}
	}
	scorer.scoreHistory(setting, risk, now)

	total := 0
	for _, signal := range scorer.signals {
		total += signal.Points
	}
	risk.Score = min(total, 100)
	switch {
	case setting.BlockThreshold > 0 && risk.Score >= setting.BlockThreshold:
		risk.Decision = model.RegistrationRiskBlocked
	case risk.Score >= setting.RewardThreshold:
		risk.Decision = model.RegistrationRiskWithheld
	default:
		risk.Decision = model.RegistrationRiskGranted
	}
	if encoded, err := common.Marshal(scorer.signals); err == nil {
		risk.Signals = string(encoded)
	}
	return scorer.signals
}

// scoreIP looks the address up in the ASN database and AbuseIPDB. Private
// and loopback addresses (a misconfigured proxy, local testing) are skipped.
func (s *riskScorer) scoreIP(ctx context.Context, setting operation_setting.RegistrationRiskSetting, risk *model.RegistrationRisk) {
	addr, err := netip.ParseAddr(risk.Ip)
	if err != nil || !addr.Unmap().IsGlobalUnicast() || addr.Unmap().IsPrivate() {
		return
	}
	var hosting, failures []string
	if path := EffectiveASNDatabasePath(setting); path != "" {
		record, found, err := asndb.Default.Lookup(path, addr)
		switch {
		case err != nil:
			failures = append(failures, "ASN database: "+err.Error())
		case found:
			risk.Asn, risk.AsName = int64(record.ASN), truncateText(record.Name, 255)
			if hostingASNs, err := operation_setting.ParseHostingASNs(setting.HostingASNs); err == nil {
				if _, ok := hostingASNs[record.ASN]; ok {
					hosting = append(hosting, fmt.Sprintf("AS%d %s", record.ASN, record.Name))
				}
			}
		}
	}
	if apiKey := strings.TrimSpace(setting.AbuseIPDBAPIKey); apiKey != "" {
		report, err := LookupAbuseIP(ctx, apiKey, risk.Ip)
		if err != nil {
			failures = append(failures, "AbuseIPDB: "+err.Error())
		} else {
			risk.UsageType, risk.AbuseScore = truncateText(report.UsageType, 128), report.Score
			if isHostingUsageType(report.UsageType) {
				hosting = append(hosting, report.UsageType)
			}
			if report.IsTor {
				s.add(operation_setting.RiskSignalIPTor, "Tor exit node")
			}
			score := min(max(report.Score, 0), 100)
			s.addPoints(operation_setting.RiskSignalIPAbuse, s.weights[operation_setting.RiskSignalIPAbuse]*score/100, fmt.Sprintf("AbuseIPDB confidence %d%%, %d reports", score, report.TotalReports))
		}
	}
	if len(hosting) > 0 {
		s.add(operation_setting.RiskSignalIPHosting, strings.Join(hosting, "; "))
	}
	if len(failures) > 0 {
		s.add(operation_setting.RiskSignalLookupFailed, strings.Join(failures, "; "))
	}
}

// scoreHistory compares the attempt with earlier registrations and with the
// inviter. Database errors are logged and the signal is skipped.
func (s *riskScorer) scoreHistory(setting operation_setting.RegistrationRiskSetting, risk *model.RegistrationRisk, now int64) {
	if risk.Ip != "" {
		count, err := model.CountRegistrationsFromIPSince(risk.Ip, now-int64(setting.IPWindowHours)*3600)
		if err != nil {
			common.SysError("registration risk IP history: " + err.Error())
		} else if count > 0 {
			s.add(operation_setting.RiskSignalIPReuse, fmt.Sprintf("%d earlier registrations from this IP within %dh", count, setting.IPWindowHours))
		}
	}
	if risk.Subnet != "" && setting.SubnetMax > 0 {
		count, err := model.CountRegistrationRisksInSubnetSince(risk.Subnet, now-24*3600)
		if err != nil {
			common.SysError("registration risk subnet history: " + err.Error())
		} else if count >= int64(setting.SubnetMax) {
			s.add(operation_setting.RiskSignalSubnetBurst, fmt.Sprintf("%d registrations from %s within 24h", count, risk.Subnet))
		}
	}
	if setting.GlobalHourlyMax > 0 {
		count, err := model.CountRegistrationRisksSince(now - 3600)
		if err != nil {
			common.SysError("registration risk global history: " + err.Error())
		} else if count >= int64(setting.GlobalHourlyMax) {
			s.add(operation_setting.RiskSignalGlobalBurst, fmt.Sprintf("%d registrations site-wide in the last hour", count))
		}
	}
	if risk.InviterId == 0 {
		return
	}
	if held, err := model.IsInviterHeld(risk.InviterId); err != nil {
		common.SysError("registration risk inviter hold: " + err.Error())
	} else if held {
		s.add(operation_setting.RiskSignalInviterHeld, fmt.Sprintf("inviter %d is on hold", risk.InviterId))
	}
	if risk.Subnet == "" {
		return
	}
	ips, err := model.InviterNetworkIPs(risk.InviterId, now-inviterNetworkLookback)
	if err != nil {
		common.SysError("registration risk inviter network: " + err.Error())
		return
	}
	for _, ip := range ips {
		if RegistrationSubnet(ip) == risk.Subnet {
			s.add(operation_setting.RiskSignalInviterNetwork, fmt.Sprintf("same network as inviter %d (%s)", risk.InviterId, risk.Subnet))
			return
		}
	}
}

// RegistrationSubnet groups an address with its neighbours: the /24 of an
// IPv4 address or the /48 of an IPv6 address.
func RegistrationSubnet(ip string) string {
	addr, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil {
		return ""
	}
	addr = addr.Unmap()
	bits := 24
	if addr.Is6() {
		bits = 48
	}
	prefix, err := addr.Prefix(bits)
	if err != nil {
		return ""
	}
	return prefix.String()
}

// automationUserAgent explains why a User-Agent does not look like a browser,
// or returns "" when it does.
func automationUserAgent(userAgent string) string {
	userAgent = strings.TrimSpace(userAgent)
	if userAgent == "" {
		return "empty User-Agent"
	}
	lower := strings.ToLower(userAgent)
	for _, marker := range automationUserAgentMarkers {
		if strings.Contains(lower, marker) {
			return "automation client: " + truncateText(userAgent, 120)
		}
	}
	if !strings.Contains(userAgent, "(") {
		return "User-Agent without platform details: " + truncateText(userAgent, 120)
	}
	return ""
}

// missingBrowserHeaders lists headers every current browser sends with a
// console request but simple HTTP clients usually omit. Only requests that
// claim to be a browser are checked.
func missingBrowserHeaders(header http.Header) string {
	if !strings.HasPrefix(strings.TrimSpace(header.Get("User-Agent")), "Mozilla/") {
		return ""
	}
	var missing []string
	for _, name := range []string{"Accept-Language", "Sec-Fetch-Mode"} {
		if strings.TrimSpace(header.Get(name)) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 {
		return ""
	}
	return "browser request without " + strings.Join(missing, ", ")
}

func isHostingUsageType(usageType string) bool {
	lower := strings.ToLower(usageType)
	return strings.Contains(lower, "data center") || strings.Contains(lower, "hosting") || strings.Contains(lower, "content delivery")
}

// RegistrationRiskStatus is shown on the settings page.
type RegistrationRiskStatus struct {
	ASNDatabase    asndb.Status      `json:"asn_database"`
	IP2Location    IP2LocationStatus `json:"ip2location"`
	AbuseIPDB      AbuseIPDBStatus   `json:"abuseipdb"`
	DefaultWeights map[string]int    `json:"default_weights"`
}

func GetRegistrationRiskStatus() RegistrationRiskStatus {
	setting := operation_setting.GetRegistrationRiskSetting()
	weights, _ := operation_setting.ParseRegistrationRiskWeights("")
	status := RegistrationRiskStatus{
		IP2Location:    GetIP2LocationStatus(setting),
		AbuseIPDB:      GetAbuseIPDBStatus(strings.TrimSpace(setting.AbuseIPDBAPIKey)),
		DefaultWeights: weights,
	}
	if path := EffectiveASNDatabasePath(setting); path != "" {
		status.ASNDatabase = asndb.Default.Status(path)
	}
	return status
}
