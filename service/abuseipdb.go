package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/cachex"
	"github.com/samber/hot"
)

const abuseIPDBCacheTTL = 24 * time.Hour

var abuseIPDBCheckURL = "https://api.abuseipdb.com/api/v2/check"
var abuseIPDBHTTPClient = &http.Client{Timeout: 5 * time.Second}

// AbuseIPReport is the part of an AbuseIPDB check the risk score uses.
type AbuseIPReport struct {
	Score        int    `json:"abuseConfidenceScore"`
	UsageType    string `json:"usageType"`
	ISP          string `json:"isp"`
	Domain       string `json:"domain"`
	CountryCode  string `json:"countryCode"`
	IsTor        bool   `json:"isTor"`
	TotalReports int    `json:"totalReports"`
}

// AbuseIPDBStatus is shown on the settings page so an operator can see the
// remaining daily allowance and why lookups stopped.
type AbuseIPDBStatus struct {
	Configured   bool   `json:"configured"`
	Remaining    int    `json:"remaining"`
	BlockedUntil int64  `json:"blocked_until"`
	LastError    string `json:"last_error"`
}

var abuseIPDBState = struct {
	sync.Mutex
	remaining    int
	blockedUntil time.Time
	lastError    string
}{remaining: -1}

var (
	abuseIPDBCache     *cachex.HybridCache[AbuseIPReport]
	abuseIPDBCacheOnce sync.Once
)

func getAbuseIPDBCache() *cachex.HybridCache[AbuseIPReport] {
	abuseIPDBCacheOnce.Do(func() {
		abuseIPDBCache = cachex.NewHybridCache[AbuseIPReport](cachex.HybridCacheConfig[AbuseIPReport]{
			Namespace: cachex.Namespace("new-api:abuseipdb:v1"),
			Redis:     common.RDB,
			RedisEnabled: func() bool {
				return common.RedisEnabled && common.RDB != nil
			},
			RedisCodec: cachex.JSONCodec[AbuseIPReport]{},
			Memory: func() *hot.HotCache[string, AbuseIPReport] {
				return hot.NewHotCache[string, AbuseIPReport](hot.LRU, 10000).
					WithTTL(abuseIPDBCacheTTL).
					WithJanitor().
					Build()
			},
		})
	})
	return abuseIPDBCache
}

var errAbuseIPDBPaused = errors.New("AbuseIPDB lookups are paused until the daily limit resets")

// LookupAbuseIP returns the AbuseIPDB report for ip, cached for a day. After
// a 429 it stops calling the API until the reset time AbuseIPDB announced.
func LookupAbuseIP(ctx context.Context, apiKey, ip string) (AbuseIPReport, error) {
	cache := getAbuseIPDBCache()
	if report, found, err := cache.Get(ip); err == nil && found {
		return report, nil
	}
	abuseIPDBState.Lock()
	paused := time.Now().Before(abuseIPDBState.blockedUntil)
	abuseIPDBState.Unlock()
	if paused {
		return AbuseIPReport{}, errAbuseIPDBPaused
	}

	report, err := fetchAbuseIPReport(ctx, apiKey, ip)
	abuseIPDBState.Lock()
	if err != nil {
		abuseIPDBState.lastError = err.Error()
	} else {
		abuseIPDBState.lastError = ""
	}
	abuseIPDBState.Unlock()
	if err != nil {
		return AbuseIPReport{}, err
	}
	if err := cache.SetWithTTL(ip, report, abuseIPDBCacheTTL); err != nil {
		common.SysError("abuseipdb cache: " + err.Error())
	}
	return report, nil
}

func fetchAbuseIPReport(ctx context.Context, apiKey, ip string) (AbuseIPReport, error) {
	query := url.Values{"ipAddress": {ip}, "maxAgeInDays": {"90"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, abuseIPDBCheckURL+"?"+query.Encode(), nil)
	if err != nil {
		return AbuseIPReport{}, err
	}
	req.Header.Set("Key", apiKey)
	req.Header.Set("Accept", "application/json")
	resp, err := abuseIPDBHTTPClient.Do(req)
	if err != nil {
		return AbuseIPReport{}, err
	}
	defer resp.Body.Close()

	abuseIPDBState.Lock()
	if remaining, err := strconv.Atoi(resp.Header.Get("X-RateLimit-Remaining")); err == nil {
		abuseIPDBState.remaining = remaining
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		wait := time.Hour
		if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && seconds > 0 {
			wait = time.Duration(seconds) * time.Second
		}
		abuseIPDBState.blockedUntil = time.Now().Add(wait)
		abuseIPDBState.remaining = 0
	}
	abuseIPDBState.Unlock()
	if resp.StatusCode != http.StatusOK {
		return AbuseIPReport{}, fmt.Errorf("AbuseIPDB returned HTTP %d", resp.StatusCode)
	}

	var body struct {
		Data AbuseIPReport `json:"data"`
	}
	if err := common.DecodeJson(resp.Body, &body); err != nil {
		return AbuseIPReport{}, err
	}
	return body.Data, nil
}

func GetAbuseIPDBStatus(apiKey string) AbuseIPDBStatus {
	abuseIPDBState.Lock()
	defer abuseIPDBState.Unlock()
	status := AbuseIPDBStatus{
		Configured: apiKey != "",
		Remaining:  abuseIPDBState.remaining,
		LastError:  abuseIPDBState.lastError,
	}
	if time.Now().Before(abuseIPDBState.blockedUntil) {
		status.BlockedUntil = abuseIPDBState.blockedUntil.Unix()
	}
	return status
}
