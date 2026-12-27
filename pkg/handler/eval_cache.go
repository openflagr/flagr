package handler

import (
	"maps"
	"sync"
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
)

type cacheContainer struct {
	idCache  map[string]*entity.Flag
	keyCache map[string]*entity.Flag
	tagCache map[string]map[uint]*entity.Flag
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
	cache           *cacheContainer
	cacheMutex      sync.RWMutex
	refreshTimeout  time.Duration
	refreshInterval time.Duration

	// fetcher is the source of flag data. It is created once in Start()
	// and reused across refresh cycles. For DB mode it wraps *gorm.DB;
	// for eval-only mode (json_file, json_http) it reads from the
	// configured file or HTTP endpoint.
	fetcher evalCacheFetcher

	// lastSnapshotVersion is the snapshotVersion read before the last successful
	// reload. The cache short-circuits when this hasn't changed, because every
	// API mutation that affects eval data creates a snapshot.
	// maxID > 0 indicates at least one successful load has occurred.
	lastSnapshotVersion snapshotVersion
}

// snapshotVersion changes whenever a flag mutation commits.
//
// maxID alone is not enough: MySQL and PostgreSQL assign snapshot IDs at insert
// time, so of two concurrent mutations the one with the lower ID can commit last
// and leave MAX(id) unchanged. Each mutation also stores its snapshot ID in
// flags.snapshot_id in the same transaction, so that late commit changes idSum.
type snapshotVersion struct {
	maxID uint
	idSum uint64
}

// GetEvalCache gets the EvalCache
var GetEvalCache = func() *EvalCache {
	singletonEvalCacheOnce.Do(func() {
		ec := &EvalCache{
			cache:           &cacheContainer{},
			refreshTimeout:  config.Config.EvalCacheRefreshTimeout,
			refreshInterval: config.Config.EvalCacheRefreshInterval,
		}
		singletonEvalCache = ec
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
	var results map[uint]*entity.Flag

	if operator == nil || *operator == models.EvaluationBatchRequestFlagTagsOperatorANY {
		results = ec.getByTagsANY(tags)
	}

	if operator != nil && *operator == models.EvaluationBatchRequestFlagTagsOperatorALL {
		results = ec.getByTagsALL(tags)
	}

	values := make([]*entity.Flag, 0, len(results))
	for _, f := range results {
		values = append(values, f)
	}

	return values
}

func (ec *EvalCache) getByTagsANY(tags []string) map[uint]*entity.Flag {
	results := map[uint]*entity.Flag{}

	ec.cacheMutex.RLock()
	defer ec.cacheMutex.RUnlock()

	for _, t := range tags {
		fSet, ok := ec.cache.tagCache[t]
		if ok {
			maps.Copy(results, fSet)
		}
	}
	return results
}

func (ec *EvalCache) getByTagsALL(tags []string) map[uint]*entity.Flag {
	results := map[uint]*entity.Flag{}

	ec.cacheMutex.RLock()
	defer ec.cacheMutex.RUnlock()

	for i, t := range tags {
		fSet, ok := ec.cache.tagCache[t]
		if !ok {
			// no flags
			return map[uint]*entity.Flag{}
		}

		if i == 0 {
			// store all the flags
			maps.Copy(results, fSet)
		} else {
			for fID := range results {
				if _, ok := fSet[fID]; !ok {
					delete(results, fID)
				}
			}

			// no flags left
			if len(results) == 0 {
				return results
			}
		}
	}

	return results
}

// GetByFlagKeyOrID gets the flag by Key or ID
func (ec *EvalCache) GetByFlagKeyOrID(keyOrID any) *entity.Flag {
	s := util.SafeString(keyOrID)

	ec.cacheMutex.RLock()
	defer ec.cacheMutex.RUnlock()

	f, ok := ec.cache.idCache[s]
	if !ok {
		f = ec.cache.keyCache[s]
	}
	return f
}

// getSnapshotVersion queries the current snapshotVersion. Returns the zero value
// on error. This is the lightweight change indicator used by the EvalCache to
// decide whether a full reload is needed.
func (ec *EvalCache) getSnapshotVersion() snapshotVersion {
	// In eval-only mode (json_file, json_http), there is no database.
	// Return zero so shortCircuitReload never short-circuits, forcing a
	// fresh fetch from the JSON source on every poll interval.
	if config.Config.EvalOnlyMode {
		return snapshotVersion{}
	}
	var v snapshotVersion
	err := getDB().Model(&entity.FlagSnapshot{}).
		Select("COALESCE(MAX(id), 0)").
		Scan(&v.maxID).Error
	if err == nil {
		// Unscoped: deleting a flag also updates its snapshot_id.
		err = getDB().Unscoped().Model(&entity.Flag{}).
			Select("COALESCE(SUM(snapshot_id), 0)").
			Scan(&v.idSum).Error
	}
	if err != nil {
		logrus.WithField("err", err).Warn(
			"failed to query the flag snapshot version, falling back to full reload")
		return snapshotVersion{}
	}
	return v
}

// shortCircuitReload checks whether the cache is still fresh by comparing the
// current snapshotVersion against the last known value. Returns true when the
// reload can be skipped.
func (ec *EvalCache) shortCircuitReload(current snapshotVersion) bool {
	ec.cacheMutex.RLock()
	defer ec.cacheMutex.RUnlock()
	return current == ec.lastSnapshotVersion && ec.lastSnapshotVersion.maxID > 0
}

// reloadMapCache reloads the evaluation cache from the database. It short-circuits
// when no new flag_snapshots have been committed, since every API mutation that
// affects evaluation data (flags, segments, variants, constraints, distributions,
// tags) creates a flag_snapshot row.
func (ec *EvalCache) reloadMapCache() error {
	if config.Config.NewRelicEnabled {
		defer config.Global.NewrelicApp.StartTransaction("eval_cache_reload", nil, nil).End()
	}

	// Read the snapshot version once, before the fetch. Using this same value
	// for both the short-circuit decision and the post-reload store guarantees
	// that lastSnapshotVersion is never newer than the data in the cache.
	preFetchVersion := ec.getSnapshotVersion()

	if ec.shortCircuitReload(preFetchVersion) {
		return nil
	}

	_, _, err := withtimeout.Do(ec.refreshTimeout, func() (any, error) {
		idCache, keyCache, tagCache, err := ec.loadAndBuildCaches()
		if err != nil {
			return nil, err
		}

		ec.cacheMutex.Lock()
		ec.cache = &cacheContainer{
			idCache:  idCache,
			keyCache: keyCache,
			tagCache: tagCache,
		}
		ec.lastSnapshotVersion = preFetchVersion
		ec.cacheMutex.Unlock()

		return nil, nil
	})

	return err
}
