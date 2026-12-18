package service

import (
	"archive/zip"
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testChromeUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

func TestRegistrationRiskRequestSignals(t *testing.T) {
	browserHeaders := map[string]string{"Accept-Language": "zh-CN,zh;q=0.9", "Sec-Fetch-Mode": "cors"}
	for _, tc := range []struct {
		name        string
		userAgent   string
		headers     map[string]string
		wantUA      bool
		wantHeaders bool
	}{
		{name: "browser", userAgent: testChromeUA, headers: browserHeaders},
		{name: "bare Mozilla token", userAgent: "Mozilla/5.0", wantUA: true, wantHeaders: true},
		{name: "HTTP library", userAgent: "python-requests/2.32.3", wantUA: true},
		{name: "headless browser", userAgent: "Mozilla/5.0 (X11; Linux x86_64) HeadlessChrome/131.0.0.0", headers: browserHeaders, wantUA: true},
		{name: "browser without fetch metadata", userAgent: testChromeUA, headers: map[string]string{"Accept-Language": "en"}, wantHeaders: true},
		{name: "empty", wantUA: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			header := http.Header{}
			header.Set("User-Agent", tc.userAgent)
			for name, value := range tc.headers {
				header.Set(name, value)
			}
			assert.Equal(t, tc.wantUA, automationUserAgent(tc.userAgent) != "")
			assert.Equal(t, tc.wantHeaders, missingBrowserHeaders(header) != "")
		})
	}
	for ip, want := range map[string]string{
		"45.141.232.143":        "45.141.232.0/24",
		"::ffff:8.219.150.152":  "8.219.150.0/24",
		"2001:db8:1234:5678::1": "2001:db8:1234::/48",
		"not an address":        "",
		" 132.243.173.237 ":     "132.243.173.0/24",
	} {
		assert.Equal(t, want, RegistrationSubnet(ip), ip)
	}
}

func TestRegistrationRiskSettingValidation(t *testing.T) {
	for _, tc := range []struct{ key, value string }{
		{"mode", "on"}, {"reward_threshold", "0"}, {"block_threshold", "101"}, {"ip_window_hours", "0"},
		{"hosting_asns", "ASX"}, {"weights", `{"ip_hosting":101}`}, {"weights", `{"unknown":1}`}, {"weights", "[]"}, {"unknown", "1"},
		{"ip2location_download_secret", "token with spaces"}, {"ip2location_update_days", "0"},
	} {
		assert.Error(t, operation_setting.ValidateRegistrationRiskOption(tc.key, tc.value), tc.key+"="+tc.value)
	}
	for _, tc := range []struct{ key, value string }{
		{"mode", "enforce"}, {"reward_threshold", "50"}, {"block_threshold", "0"}, {"weights", ""}, {"weights", `{"ip_hosting":10}`},
		{"hosting_asns", "AS45102 # Alibaba\n16509, as14618\n\n"},
	} {
		assert.NoError(t, operation_setting.ValidateRegistrationRiskOption(tc.key, tc.value), tc.key+"="+tc.value)
	}
	asns, err := operation_setting.ParseHostingASNs("AS45102 # Alibaba\n16509, as14618")
	require.NoError(t, err)
	assert.Equal(t, map[uint32]struct{}{45102: {}, 16509: {}, 14618: {}}, asns)
	weights, err := operation_setting.ParseRegistrationRiskWeights(`{"ua_automation":5}`)
	require.NoError(t, err)
	assert.Equal(t, 5, weights[operation_setting.RiskSignalUAAutomation])
	assert.Equal(t, 40, weights[operation_setting.RiskSignalIPHosting], "unlisted signals keep their default")
}

// useRegistrationRiskTest points AbuseIPDB at a fake server, applies risk
// settings, and gives the test empty risk tables.
func useRegistrationRiskTest(t *testing.T, settings map[string]string) *atomic.Int32 {
	t.Helper()
	require.NoError(t, model.DB.AutoMigrate(&model.RegistrationRisk{}, &model.ReferralHold{}, &model.UserSession{}))
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		assert.Equal(t, "test-key", r.Header.Get("Key"))
		w.Header().Set("X-RateLimit-Remaining", "999")
		switch r.URL.Query().Get("ipAddress") {
		case "198.51.100.66":
			w.Header().Set("Retry-After", "120")
			w.WriteHeader(http.StatusTooManyRequests)
		case "203.0.113.9":
			_, _ = w.Write([]byte(`{"data":{"abuseConfidenceScore":0,"usageType":"Fixed Line ISP","isTor":false}}`))
		default:
			_, _ = w.Write([]byte(`{"data":{"abuseConfidenceScore":75,"usageType":"Data Center/Web Hosting/Transit","isTor":false,"totalReports":84}}`))
		}
	}))
	previousURL, previousClient := abuseIPDBCheckURL, abuseIPDBHTTPClient
	abuseIPDBCheckURL, abuseIPDBHTTPClient = server.URL, server.Client()
	resetAbuseIPDB := func() {
		require.NoError(t, getAbuseIPDBCache().Purge())
		abuseIPDBState.Lock()
		abuseIPDBState.remaining, abuseIPDBState.blockedUntil, abuseIPDBState.lastError = -1, time.Time{}, ""
		abuseIPDBState.Unlock()
	}
	resetAbuseIPDB()

	risk := config.GlobalConfig.Get("registration_risk")
	original, err := config.ConfigToMap(risk)
	require.NoError(t, err)
	values := map[string]string{
		"mode": operation_setting.RegistrationRiskModeEnforce, "abuseipdb_api_key": "test-key", "asn_mmdb_path": "", "ip2location_download_secret": "",
		"reward_threshold": "50", "block_threshold": "0", "weights": "", "subnet_max": "2", "global_hourly_max": "0", "ip_window_hours": "168",
	}
	for key, value := range settings {
		values[key] = value
	}
	require.NoError(t, config.UpdateConfigFromMap(risk, values))
	t.Cleanup(func() {
		server.Close()
		abuseIPDBCheckURL, abuseIPDBHTTPClient = previousURL, previousClient
		resetAbuseIPDB()
		require.NoError(t, config.UpdateConfigFromMap(risk, original))
		require.NoError(t, model.DB.Exec("DELETE FROM registration_risks").Error)
		require.NoError(t, model.DB.Exec("DELETE FROM referral_holds").Error)
		require.NoError(t, model.DB.Exec("DELETE FROM users").Error)
	})
	return &calls
}

func signupContext(ip, userAgent string, browser bool) *gin.Context {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/api/user/register", nil)
	c.Request.RemoteAddr = ip + ":40000"
	c.Request.Header.Set("User-Agent", userAgent)
	if browser {
		c.Request.Header.Set("Accept-Language", "en-US")
		c.Request.Header.Set("Sec-Fetch-Mode", "cors")
	}
	return c
}

func signalPoints(t *testing.T, risk *model.RegistrationRisk) map[string]int {
	t.Helper()
	var signals []model.RiskSignal
	require.NoError(t, common.UnmarshalJsonStr(risk.Signals, &signals))
	points := map[string]int{}
	for _, signal := range signals {
		points[signal.Code] = signal.Points
	}
	return points
}

func TestAssessRegistrationScoresAndDecides(t *testing.T) {
	t.Run("scripted sign-up from a data center is withheld", func(t *testing.T) {
		calls := useRegistrationRiskTest(t, nil)
		risk := AssessRegistration(signupContext("8.219.150.152", "Mozilla/5.0", false), RegistrationRiskInput{Method: "password"})
		require.NotNil(t, risk)
		assert.Equal(t, map[string]int{"ip_hosting": 40, "ip_abuse": 30, "ua_automation": 40, "browser_headers": 20}, signalPoints(t, risk))
		assert.Equal(t, 100, risk.Score)
		assert.Equal(t, model.RegistrationRiskWithheld, risk.Decision)
		assert.True(t, risk.WithholdsReward())
		assert.False(t, risk.Blocks())
		assert.Equal(t, "Data Center/Web Hosting/Transit", risk.UsageType)
		assert.Equal(t, 75, risk.AbuseScore)
		assert.Equal(t, "8.219.150.0/24", risk.Subnet)
		// The AbuseIPDB answer is cached per IP.
		AssessRegistration(signupContext("8.219.150.152", testChromeUA, true), RegistrationRiskInput{Method: "password"})
		assert.Equal(t, int32(1), calls.Load())
		assert.Equal(t, 999, GetAbuseIPDBStatus("test-key").Remaining)
	})

	t.Run("browser on a residential line is granted", func(t *testing.T) {
		useRegistrationRiskTest(t, nil)
		risk := AssessRegistration(signupContext("203.0.113.9", testChromeUA, true), RegistrationRiskInput{Method: "password"})
		assert.Empty(t, signalPoints(t, risk))
		assert.Equal(t, model.RegistrationRiskGranted, risk.Decision)
		assert.False(t, risk.WithholdsReward())
	})

	t.Run("observe mode records without withholding and off mode skips", func(t *testing.T) {
		useRegistrationRiskTest(t, map[string]string{"mode": operation_setting.RegistrationRiskModeObserve})
		risk := AssessRegistration(signupContext("8.219.150.152", "Mozilla/5.0", false), RegistrationRiskInput{Method: "password"})
		assert.Equal(t, model.RegistrationRiskWithheld, risk.Decision)
		assert.False(t, risk.WithholdsReward())
		require.NoError(t, config.UpdateConfigFromMap(config.GlobalConfig.Get("registration_risk"), map[string]string{"mode": operation_setting.RegistrationRiskModeOff}))
		assert.Nil(t, AssessRegistration(signupContext("8.219.150.152", "Mozilla/5.0", false), RegistrationRiskInput{Method: "password"}))
	})

	t.Run("block threshold and weight overrides", func(t *testing.T) {
		useRegistrationRiskTest(t, map[string]string{"block_threshold": "90"})
		risk := AssessRegistration(signupContext("8.219.150.152", "Mozilla/5.0", false), RegistrationRiskInput{Method: "password"})
		assert.Equal(t, model.RegistrationRiskBlocked, risk.Decision)
		assert.True(t, risk.Blocks())
		require.NoError(t, config.UpdateConfigFromMap(config.GlobalConfig.Get("registration_risk"), map[string]string{"weights": `{"ua_automation":0,"browser_headers":0}`}))
		risk = AssessRegistration(signupContext("8.219.150.152", "Mozilla/5.0", false), RegistrationRiskInput{Method: "password"})
		assert.Equal(t, map[string]int{"ip_hosting": 40, "ip_abuse": 30}, signalPoints(t, risk))
		assert.Equal(t, model.RegistrationRiskWithheld, risk.Decision)
	})

	t.Run("history and inviter signals", func(t *testing.T) {
		useRegistrationRiskTest(t, nil)
		now := common.GetTimestamp()
		inviter := model.User{Username: "risk-inviter", AffCode: "risk-inviter", Status: common.UserStatusEnabled, RegisterIp: "203.0.113.200"}
		require.NoError(t, model.DB.Create(&inviter).Error)
		require.NoError(t, model.DB.Create(&model.User{Username: "risk-earlier", AffCode: "risk-earlier", RegisterIp: "203.0.113.9"}).Error)
		for range 2 {
			require.NoError(t, model.DB.Create(&model.RegistrationRisk{Ip: "203.0.113.50", Subnet: "203.0.113.0/24", CreatedAt: now}).Error)
		}
		require.NoError(t, model.DB.Create(&model.ReferralHold{InviterID: inviter.Id, Status: model.ReferralHoldHeld, CreatedAt: now, UpdatedAt: now}).Error)
		risk := AssessRegistration(signupContext("203.0.113.9", testChromeUA, true), RegistrationRiskInput{Method: "oauth:github", InviterID: inviter.Id})
		assert.Equal(t, map[string]int{"ip_reuse": 30, "subnet_burst": 30, "inviter_held": 50, "inviter_network": 30}, signalPoints(t, risk))
		assert.Equal(t, 100, risk.Score)
		assert.Equal(t, inviter.Id, risk.InviterId)
	})

	t.Run("AbuseIPDB daily limit pauses lookups", func(t *testing.T) {
		calls := useRegistrationRiskTest(t, map[string]string{"weights": `{"lookup_failed":10}`})
		risk := AssessRegistration(signupContext("198.51.100.66", testChromeUA, true), RegistrationRiskInput{Method: "password"})
		assert.Equal(t, map[string]int{"lookup_failed": 10}, signalPoints(t, risk))
		_, err := LookupAbuseIP(t.Context(), "test-key", "198.51.100.67")
		assert.ErrorIs(t, err, errAbuseIPDBPaused)
		assert.Equal(t, int32(1), calls.Load(), "no request is sent while paused")
		status := GetAbuseIPDBStatus("test-key")
		assert.Zero(t, status.Remaining)
		assert.Greater(t, status.BlockedUntil, time.Now().Unix())
	})
}

// testASNDatabase is a GeoLite2-ASN layout MMDB written with mmdbwriter. It
// maps 8.219.150.0/24 to AS45102 (Alibaba Cloud), 203.0.113.0/24 to AS64500
// and 198.51.100.0/24 to AS64501.
const testASNDatabase = "../pkg/asndb/testdata/test-asn.mmdb"

func TestAssessRegistrationReadsTheASNDatabase(t *testing.T) {
	path, err := filepath.Abs(testASNDatabase)
	require.NoError(t, err)
	useRegistrationRiskTest(t, map[string]string{"abuseipdb_api_key": "", "asn_mmdb_path": path})
	risk := AssessRegistration(signupContext("8.219.150.152", testChromeUA, true), RegistrationRiskInput{Method: "password"})
	assert.Equal(t, int64(45102), risk.Asn)
	assert.Equal(t, map[string]int{"ip_hosting": 40}, signalPoints(t, risk), "AS45102 is on the default hosting list")
	risk = AssessRegistration(signupContext("203.0.113.9", testChromeUA, true), RegistrationRiskInput{Method: "password"})
	assert.Equal(t, int64(64500), risk.Asn)
	assert.Empty(t, signalPoints(t, risk))
}

func TestIP2LocationUpdateDownloadsAndValidates(t *testing.T) {
	database, err := os.ReadFile(testASNDatabase)
	require.NoError(t, err)
	archive := func(files map[string][]byte) []byte {
		var buffer bytes.Buffer
		writer := zip.NewWriter(&buffer)
		for name, content := range files {
			entry, err := writer.Create(name)
			require.NoError(t, err)
			_, err = entry.Write(content)
			require.NoError(t, err)
		}
		require.NoError(t, writer.Close())
		return buffer.Bytes()
	}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		assert.Equal(t, "DBASNLITEMMDB", r.URL.Query().Get("file"))
		switch r.URL.Query().Get("token") {
		case "goodtoken":
			_, _ = w.Write(archive(map[string][]byte{"LICENSE_LITE.TXT": []byte("CC BY-SA 4.0"), "IP2LOCATION-LITE-ASN.MMDB": database}))
		case "emptyarchive":
			_, _ = w.Write(archive(map[string][]byte{"README_LITE.TXT": []byte("readme")}))
		case "brokendb":
			_, _ = w.Write(archive(map[string][]byte{"IP2LOCATION-LITE-ASN.MMDB": []byte("not a database")}))
		default:
			_, _ = w.Write([]byte("NO PERMISSION"))
		}
	}))
	previousURL, previousClient, previousDir := ip2locationDownloadURL, ip2locationHTTPClient, ip2locationDir
	ip2locationDownloadURL, ip2locationHTTPClient, ip2locationDir = server.URL+"/download/", server.Client(), t.TempDir()
	resetState := func() {
		ip2locationState.Lock()
		ip2locationState.lastAttempt, ip2locationState.lastSuccess, ip2locationState.lastError, ip2locationState.updating = time.Time{}, time.Time{}, "", false
		ip2locationState.Unlock()
	}
	resetState()
	t.Cleanup(func() {
		server.Close()
		ip2locationDownloadURL, ip2locationHTTPClient, ip2locationDir = previousURL, previousClient, previousDir
		resetState()
	})
	useRegistrationRiskTest(t, map[string]string{"abuseipdb_api_key": "", "ip2location_download_secret": "goodtoken"})
	risk := config.GlobalConfig.Get("registration_risk")

	assert.True(t, ip2locationUpdateDue(time.Now()), "a missing database is due")
	require.NoError(t, UpdateIP2LocationASN(t.Context()))
	installed, err := os.ReadFile(ManagedASNDatabasePath())
	require.NoError(t, err)
	assert.Equal(t, database, installed)
	assert.False(t, ip2locationUpdateDue(time.Now()))
	assert.True(t, ip2locationUpdateDue(time.Now().Add(8*24*time.Hour)), "a database older than the update interval is due")
	// With no ASN path configured, scoring uses the downloaded database.
	assessed := AssessRegistration(signupContext("8.219.150.152", testChromeUA, true), RegistrationRiskInput{Method: "password"})
	assert.Equal(t, int64(45102), assessed.Asn)
	status := GetRegistrationRiskStatus()
	assert.True(t, status.ASNDatabase.Loaded)
	assert.True(t, status.IP2Location.Configured)
	assert.NotZero(t, status.IP2Location.LastSuccess)

	// Failed downloads keep the installed database and never echo the token.
	for _, tc := range []struct{ token, want string }{
		{"badtoken", "NO PERMISSION"},
		{"emptyarchive", "does not contain"},
		{"brokendb", "invalid"},
	} {
		require.NoError(t, config.UpdateConfigFromMap(risk, map[string]string{"ip2location_download_secret": tc.token}))
		err := UpdateIP2LocationASN(t.Context())
		require.Error(t, err, tc.token)
		assert.Contains(t, err.Error(), tc.want)
		assert.NotContains(t, err.Error(), tc.token)
		installed, readErr := os.ReadFile(ManagedASNDatabasePath())
		require.NoError(t, readErr)
		assert.Equal(t, database, installed, tc.token)
	}
	entries, err := os.ReadDir(ip2locationDir)
	require.NoError(t, err)
	assert.Len(t, entries, 1, "temporary files are removed")
	requestsBefore := requests.Load()
	require.NoError(t, os.Remove(ManagedASNDatabasePath()))
	assert.False(t, ip2locationUpdateDue(time.Now()), "a failed attempt waits for the retry interval")
	assert.Equal(t, requestsBefore, requests.Load())
	assert.NotEmpty(t, GetIP2LocationStatus(operation_setting.GetRegistrationRiskSetting()).LastError)

	require.NoError(t, config.UpdateConfigFromMap(risk, map[string]string{"ip2location_download_secret": ""}))
	assert.ErrorIs(t, UpdateIP2LocationASN(t.Context()), errIP2LocationNotConfigured)
}
