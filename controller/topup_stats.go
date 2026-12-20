package controller

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

// Revenue statistics read every paid order of a range, so each answer is kept
// for a minute; admins reopening the order history reuse it.
const (
	revenueStatsCacheTTL        = time.Minute
	revenueStatsCacheMaxEntries = 256
	defaultRevenueRange         = "30d"
	defaultRevenueTopUsers      = 10
	maxRevenueTopUsers          = 100
)

type revenueStatsCacheEntry struct {
	expiresAt time.Time
	data      any
}

var (
	revenueStatsCacheMu sync.Mutex
	revenueStatsCache   = map[string]revenueStatsCacheEntry{}
)

// revenueStatsLocation is the time zone days, weeks and months are counted in:
// the browser's IANA zone, else its UTC offset in minutes east of UTC, else the
// server's zone.
func revenueStatsLocation(c *gin.Context) *time.Location {
	if name := strings.TrimSpace(c.Query("tz")); name != "" && len(name) <= 64 {
		if location, err := time.LoadLocation(name); err == nil {
			return location
		}
	}
	if offset, err := strconv.Atoi(c.Query("tz_offset")); err == nil && offset >= -14*60 && offset <= 14*60 {
		sign, minutes := '+', offset
		if offset < 0 {
			sign, minutes = '-', -offset
		}
		return time.FixedZone(fmt.Sprintf("UTC%c%02d:%02d", sign, minutes/60, minutes%60), offset*60)
	}
	return time.Local
}

// serveRevenueStats answers from the cache, or computes and caches the result.
func serveRevenueStats(c *gin.Context, key string, compute func() (any, error)) {
	now := time.Now()
	revenueStatsCacheMu.Lock()
	entry, ok := revenueStatsCache[key]
	revenueStatsCacheMu.Unlock()
	if ok && now.Before(entry.expiresAt) {
		common.ApiSuccess(c, entry.data)
		return
	}
	data, err := compute()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	revenueStatsCacheMu.Lock()
	for cachedKey, cached := range revenueStatsCache {
		if !now.Before(cached.expiresAt) {
			delete(revenueStatsCache, cachedKey)
		}
	}
	if len(revenueStatsCache) >= revenueStatsCacheMaxEntries {
		clear(revenueStatsCache)
	}
	revenueStatsCache[key] = revenueStatsCacheEntry{expiresAt: now.Add(revenueStatsCacheTTL), data: data}
	revenueStatsCacheMu.Unlock()
	common.ApiSuccess(c, data)
}

// GetRevenueStatsOverview compares today, this week and this month with the
// previous periods.
func GetRevenueStatsOverview(c *gin.Context) {
	location := revenueStatsLocation(c)
	serveRevenueStats(c, "overview|"+location.String(), func() (any, error) {
		return model.GetRevenueOverview(time.Now().In(location))
	})
}

// GetRevenueStatsTrend buckets revenue by day, week or month.
func GetRevenueStatsTrend(c *gin.Context) {
	location := revenueStatsLocation(c)
	granularity := c.DefaultQuery("granularity", model.RevenueGranularityDay)
	rangeKey := c.DefaultQuery("range", defaultRevenueRange)
	revenueRange, ok := model.RevenueRanges[rangeKey]
	if !ok || !model.IsRevenueGranularity(granularity) {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	serveRevenueStats(c, "trend|"+granularity+"|"+rangeKey+"|"+location.String(), func() (any, error) {
		return model.GetRevenueTrend(time.Now().In(location), granularity, revenueRange)
	})
}

// GetRevenueStatsPayers describes the paying users of a range.
func GetRevenueStatsPayers(c *gin.Context) {
	location := revenueStatsLocation(c)
	rangeKey := c.DefaultQuery("range", defaultRevenueRange)
	revenueRange, ok := model.RevenueRanges[rangeKey]
	if !ok {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	serveRevenueStats(c, "payers|"+rangeKey+"|"+location.String(), func() (any, error) {
		return model.GetRevenuePayers(time.Now().In(location), revenueRange)
	})
}

// GetRevenueStatsMonthly summarizes the last months.
func GetRevenueStatsMonthly(c *gin.Context) {
	location := revenueStatsLocation(c)
	months, err := strconv.Atoi(c.DefaultQuery("months", "12"))
	if err != nil || months < 1 || months > model.MaxRevenueMonths {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	serveRevenueStats(c, "monthly|"+strconv.Itoa(months)+"|"+location.String(), func() (any, error) {
		return model.GetRevenueMonthly(time.Now().In(location), months)
	})
}

// GetRevenueStatsTopUsers ranks the users who paid the most in a range.
func GetRevenueStatsTopUsers(c *gin.Context) {
	location := revenueStatsLocation(c)
	rangeKey := c.DefaultQuery("range", defaultRevenueRange)
	revenueRange, ok := model.RevenueRanges[rangeKey]
	limit, err := strconv.Atoi(c.DefaultQuery("limit", strconv.Itoa(defaultRevenueTopUsers)))
	if !ok || err != nil || limit < 1 || limit > maxRevenueTopUsers {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	serveRevenueStats(c, "top-users|"+rangeKey+"|"+strconv.Itoa(limit)+"|"+location.String(), func() (any, error) {
		return model.GetRevenueTopUsers(time.Now().In(location), revenueRange, limit)
	})
}
