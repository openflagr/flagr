package handler

import (
	"maps"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/openflagr/flagr/swagger_gen/models"

	"github.com/openflagr/flagr/pkg/config"
	"github.com/openflagr/flagr/pkg/entity"
	"github.com/openflagr/flagr/pkg/util"

	"github.com/sirupsen/logrus"
	"github.com/zhouzhuojie/withtimeout"
)

var (
	singletonEvalCache     *EvalCache
	singletonEvalCacheOnce sync.Once
	emptyCacheContainer    = &cacheContainer{}
)

type cacheContainer struct {
	idCache     map[uint]*entity.Flag
	keyCache    map[string]*entity.Flag
	tagCache    map[string]map[uint]*entity.Flag
	snapshotSum uint64
}

// getFetcher returns the flag data fetcher, creating and caching it on first
// call. Subsequent calls reuse the cached instance across refresh cycles.
// Tests calling reloadMapCache directly without going through Start() trigger
// lazy init via newFetcher() on their first call; the cached instance persists
// within the singleton, which is fine within a single test process.
func (ec *EvalCache) getFetcher() evalCacheFetcher {
	if ec.fetcher != nil {
		return ec.fetcher
	}
	f, err := newFetcher()
	if err != nil {
		panic(err)
	}
	ec.fetcher = f
	return f
}

// EvalCache is the in-memory cache just for evaluation
type EvalCache struct {
	cache           atomic.Pointer[cacheContainer]
	refreshTimeout  time.Duration
	refreshInterval time.Duration

	// fetcher is the source of flag data. It is created once in Start()
	// and reused across refresh cycles. For DB mode it wraps *gorm.DB;
	// for eval-only mode (json_file, json_http) it reads from the
	// configured file or HTTP endpoint.
	fetcher evalCacheFetcher
}

func (ec *EvalCache) loadCache() *cacheContainer {
	if c := ec.cache.Load(); c != nil {
		return c
	}
	return emptyCacheContainer
}

func newEvalCacheWithContainer(c *cacheContainer) *EvalCache {
	ec := &EvalCache{}
	ec.cache.Store(c)
	return ec
}

// newestSnapshotIDsToSum is how many of the newest snapshots getSumOfNewestSnapshotIDs sums.
// A mutation is missed only if this many newer ones commit while it is still open.
const newestSnapshotIDsToSum = 100

// GetEvalCache gets the EvalCache
var GetEvalCache = func() *EvalCache {
	singletonEvalCacheOnce.Do(func() {
		singletonEvalCache = &EvalCache{
			refreshTimeout:  config.Config.EvalCacheRefreshTimeout,
			refreshInterval: config.Config.EvalCacheRefreshInterval,
		}
	})
	return singletonEvalCache
}

func (ec *EvalCache) Start() {
	// Ensure a fresh fetcher — the singleton may carry a stale one from
	// a previous test that set ec.fetcher directly. The fetcher is created
	// lazily on the first reloadMapCache call and reused thereafter.
	ec.fetcher = nil
	err := ec.reloadMapCache()
	if err != nil {
		panic(err)
	}
	go func() {
		for range time.Tick(ec.refreshInterval) {
			err := ec.reloadMapCache()
			if err != nil {
				logrus.WithField("err", err).Error("reload evaluation cache error")
			}
		}
	}()
}

func (ec *EvalCache) GetByTags(tags []string, operator *string) []*entity.Flag {
	if len(tags) == 0 {
		return nil
	}
	op := models.EvaluationBatchRequestFlagTagsOperatorANY
	if operator != nil {
		op = *operator
	}
	tagCache := ec.loadCache().tagCache
	switch op {
	case models.EvaluationBatchRequestFlagTagsOperatorANY:
		return getByTagsANY(tagCache, tags)
	case models.EvaluationBatchRequestFlagTagsOperatorALL:
		return getByTagsALL(tagCache, tags)
	default:
		return nil
	}
}

func getByTagsANY(tagCache map[string]map[uint]*entity.Flag, tags []string) []*entity.Flag {
	results := make(map[uint]*entity.Flag)
	for _, t := range tags {
		maps.Copy(results, tagCache[t])
	}
	return slices.Collect(maps.Values(results))
}

func getByTagsALL(tagCache map[string]map[uint]*entity.Flag, tags []string) []*entity.Flag {
	var values []*entity.Flag
	for fID, f := range tagCache[tags[0]] {
		matched := true
		for _, t := range tags[1:] {
			if _, ok := tagCache[t][fID]; !ok {
				matched = false
				break
			}
		}
		if matched {
			values = append(values, f)
		}
	}
	return values
}

// GetByFlagKeyOrID gets the flag by Key or ID
func (ec *EvalCache) GetByFlagKeyOrID(keyOrID any) *entity.Flag {
	c := ec.loadCache()
	// Fast path for int64 flag IDs (EvalContext.FlagID, Exposure.FlagID) to avoid string formatting.
	if id, ok := keyOrID.(int64); ok && id > 0 {
		if f := c.idCache[uint(id)]; f != nil {
			return f
		}
	}
	s := util.SafeString(keyOrID)
	if id, err := strconv.ParseUint(s, 10, 64); err == nil && strconv.FormatUint(id, 10) == s {
		if f := c.idCache[uint(id)]; f != nil {
			return f
		}
	}
	return c.keyCache[s]
}

// getSumOfNewestSnapshotIDs returns the sum of the newest flag_snapshot IDs, or 0 on error.
// This is the lightweight change indicator used by the EvalCache to decide whether
// a full reload is needed. It reads a fixed number of rows through the primary key.
//
// MAX(id) is not enough: MySQL and PostgreSQL assign IDs at insert time, so of two
// concurrent mutations the one with the lower ID can commit last and leave MAX(id)
// unchanged. The sum increases for every new ID in the window, in any commit order.
func (ec *EvalCache) getSumOfNewestSnapshotIDs() uint64 {
	// In eval-only mode (json_file, json_http), there is no database.
	// Return 0 so shortCircuitReload never short-circuits, forcing a
	// fresh fetch from the JSON source on every poll interval.
	if config.Config.EvalOnlyMode {
		return 0
	}
	newest := getDB().Unscoped().Model(&entity.FlagSnapshot{}).
		Select("id").
		Order("id DESC").
		Limit(newestSnapshotIDsToSum)
	var sumOfNewestSnapshotIDs uint64
	if err := getDB().Table("(?) AS newest", newest).
		Select("COALESCE(SUM(id), 0)").
		Scan(&sumOfNewestSnapshotIDs).Error; err != nil {
		logrus.WithField("err", err).Warn(
			"failed to query the sum of newest flag_snapshots IDs, falling back to full reload")
		return 0
	}
	return sumOfNewestSnapshotIDs
}

// shortCircuitReload checks whether the cache is still fresh by comparing the
// current sum of newest snapshot IDs against the last known value. Returns true when the
// reload can be skipped.
func (ec *EvalCache) shortCircuitReload(currentSumOfNewestSnapshotIDs uint64) bool {
	last := ec.loadCache().snapshotSum
	return currentSumOfNewestSnapshotIDs == last && last > 0
}

// reloadMapCache reloads the evaluation cache from the database. It short-circuits
// when no new flag_snapshots have been committed, since every API mutation that
// affects evaluation data (flags, segments, variants, constraints, distributions,
// tags) creates a flag_snapshot row.
func (ec *EvalCache) reloadMapCache() error {
	if config.Config.NewRelicEnabled {
		defer config.Global.NewrelicApp.StartTransaction("eval_cache_reload", nil, nil).End()
	}

	// Read the sum once, before the fetch. Storing it inside the container
	// before swapping ec.cache guarantees the sum and cache data are updated atomically.
	preFetchSumOfNewestSnapshotIDs := ec.getSumOfNewestSnapshotIDs()

	if ec.shortCircuitReload(preFetchSumOfNewestSnapshotIDs) {
		return nil
	}

	_, _, err := withtimeout.Do(ec.refreshTimeout, func() (any, error) {
		container, err := ec.loadAndBuildCaches()
		if err != nil {
			return nil, err
		}

		container.snapshotSum = preFetchSumOfNewestSnapshotIDs
		ec.cache.Store(container)

		return nil, nil
	})

	return err
}
