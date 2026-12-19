package service

import (
	"context"
	"maps"
	"strconv"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/bytedance/gopkg/util/gopool"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
)

// In-flight counts are the requests in progress per channel and per API key,
// shown in the channel and API key tables. The relay path only touches an
// in-process map. With Redis enabled every node publishes its counts each
// inFlightPublishInterval, and a read adds the other nodes' latest published
// counts to this node's live ones.
const (
	inFlightContextKey      = "in_flight_request"
	inFlightPublishInterval = 2 * time.Second
	inFlightSnapshotTTL     = 10 * time.Second
	inFlightNodeForgetAfter = time.Minute
	inFlightNodesKey        = "in_flight:nodes"
	inFlightNodeKeyPrefix   = "in_flight:node:"
	inFlightChannelField    = "c"
	inFlightTokenField      = "t"
)

type inFlightCounter struct {
	mu     sync.Mutex
	counts map[int]int
}

var (
	channelInFlight = &inFlightCounter{counts: map[int]int{}}
	tokenInFlight   = &inFlightCounter{counts: map[int]int{}}
)

func (counter *inFlightCounter) add(id int, delta int) {
	counter.mu.Lock()
	defer counter.mu.Unlock()
	count := counter.counts[id] + delta
	if count > 0 {
		counter.counts[id] = count
		return
	}
	delete(counter.counts, id)
}

func (counter *inFlightCounter) snapshot() map[int]int {
	counter.mu.Lock()
	defer counter.mu.Unlock()
	return maps.Clone(counter.counts)
}

// inFlightRequest is what one request holds: its API key, and the channel of
// its current attempt. A retry moves the channel hold; the end releases both.
type inFlightRequest struct {
	mu        sync.Mutex
	tokenID   int
	channelID int
	ended     bool
}

// TrackInFlight counts the request against its API key (0 for none) and lets
// HoldInFlightChannel count its channel attempts, until the returned end
// function runs. The caller must defer it. A request that is already tracked
// gets a no-op, so the outermost owner releases everything.
func TrackInFlight(c *gin.Context, tokenID int) (end func()) {
	if _, exists := c.Get(inFlightContextKey); exists {
		return func() {}
	}
	request := &inFlightRequest{tokenID: tokenID}
	if tokenID > 0 {
		tokenInFlight.add(tokenID, 1)
	}
	c.Set(inFlightContextKey, request)
	return request.end
}

func (request *inFlightRequest) end() {
	request.mu.Lock()
	defer request.mu.Unlock()
	if request.ended {
		return
	}
	request.ended = true
	if request.channelID > 0 {
		channelInFlight.add(request.channelID, -1)
	}
	if request.tokenID > 0 {
		tokenInFlight.add(request.tokenID, -1)
	}
}

// HoldInFlightChannel counts the request's current attempt against channelID
// and stops counting the channel of its previous attempt. Call it wherever the
// request's channel changes. Untracked requests, such as channel tests, and
// requests that already ended are not counted.
func HoldInFlightChannel(c *gin.Context, channelID int) {
	value, exists := c.Get(inFlightContextKey)
	if !exists {
		return
	}
	request := value.(*inFlightRequest)
	request.mu.Lock()
	defer request.mu.Unlock()
	if request.ended || request.channelID == channelID {
		return
	}
	if request.channelID > 0 {
		channelInFlight.add(request.channelID, -1)
	}
	request.channelID = channelID
	if channelID > 0 {
		channelInFlight.add(channelID, 1)
	}
}

// ChannelInFlightCounts returns the requests in progress on each channel, on
// all nodes when Redis is enabled.
func ChannelInFlightCounts(ids []int) map[int]int {
	return inFlightCounts(channelInFlight, inFlightChannelField, ids)
}

// TokenInFlightCounts returns the requests in progress with each API key, on
// all nodes when Redis is enabled.
func TokenInFlightCounts(ids []int) map[int]int {
	return inFlightCounts(tokenInFlight, inFlightTokenField, ids)
}

func inFlightCounts(counter *inFlightCounter, field string, ids []int) map[int]int {
	counts := make(map[int]int, len(ids))
	counter.mu.Lock()
	for _, id := range ids {
		counts[id] = counter.counts[id]
	}
	counter.mu.Unlock()
	if len(ids) == 0 || !common.RedisEnabled || common.RDB == nil {
		return counts
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	// Every registered node is read: a node that stopped publishing has no
	// snapshot left once its TTL, kept by the Redis clock, runs out.
	nodes, err := common.RDB.ZRange(ctx, inFlightNodesKey, 0, -1).Result()
	if err != nil {
		common.SysLog(common.LogText("failed to read in-flight nodes: %s", err.Error()))
		return counts
	}
	fields := make([]string, len(ids))
	for i, id := range ids {
		fields[i] = field + strconv.Itoa(id)
	}
	pipe := common.RDB.Pipeline()
	reads := make([]*redis.SliceCmd, 0, len(nodes))
	for _, node := range nodes {
		if node != common.NodeName {
			reads = append(reads, pipe.HMGet(ctx, inFlightNodeKeyPrefix+node, fields...))
		}
	}
	if len(reads) == 0 {
		return counts
	}
	if _, err := pipe.Exec(ctx); err != nil {
		common.SysLog(common.LogText("failed to read in-flight counts of other nodes: %s", err.Error()))
		return counts
	}
	for _, read := range reads {
		for i, value := range read.Val() {
			if raw, ok := value.(string); ok {
				count, _ := strconv.Atoi(raw)
				counts[ids[i]] += count
			}
		}
	}
	return counts
}

// PublishInFlightCounts replaces this node's published in-flight counts with
// its current ones and keeps the node registered for readers.
func PublishInFlightCounts() error {
	fields := make(map[string]any)
	for id, count := range channelInFlight.snapshot() {
		fields[inFlightChannelField+strconv.Itoa(id)] = count
	}
	for id, count := range tokenInFlight.snapshot() {
		fields[inFlightTokenField+strconv.Itoa(id)] = count
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	now := time.Now()
	key := inFlightNodeKeyPrefix + common.NodeName
	pipe := common.RDB.TxPipeline()
	pipe.Del(ctx, key)
	if len(fields) > 0 {
		pipe.HSet(ctx, key, fields)
		pipe.Expire(ctx, key, inFlightSnapshotTTL)
	}
	pipe.ZAdd(ctx, inFlightNodesKey, &redis.Z{Score: float64(now.Unix()), Member: common.NodeName})
	pipe.ZRemRangeByScore(ctx, inFlightNodesKey, "-inf", strconv.FormatInt(now.Add(-inFlightNodeForgetAfter).Unix(), 10))
	pipe.Expire(ctx, inFlightNodesKey, inFlightNodeForgetAfter)
	_, err := pipe.Exec(ctx)
	return err
}

// StartInFlightPublisher publishes this node's in-flight counts while Redis
// is enabled, so that every node's tables show the requests of all nodes.
func StartInFlightPublisher() {
	if !common.RedisEnabled {
		return
	}
	gopool.Go(func() {
		ticker := time.NewTicker(inFlightPublishInterval)
		defer ticker.Stop()
		failing := false
		for range ticker.C {
			err := PublishInFlightCounts()
			if err != nil && !failing {
				common.SysLog(common.LogText("failed to publish in-flight counts: %s", err.Error()))
			}
			failing = err != nil
		}
	})
}
