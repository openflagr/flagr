package handler

import (
	"github.com/openflagr/flagr/swagger_gen/models"
	"testing"
	"time"

	"github.com/openflagr/flagr/pkg/entity"
	"github.com/openflagr/flagr/pkg/notification"

	"github.com/prashantv/gostub"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestGetByFlagKeyOrID(t *testing.T) {
	fixtureFlag := entity.GenFixtureFlag()
	db := entity.PopulateTestDB(fixtureFlag)

	tmpDB, dbErr := db.DB()
	if dbErr != nil {
		t.Errorf("Failed to get database")
	}

	defer tmpDB.Close()
	defer gostub.StubFunc(&getDB, db).Reset()

	ec := GetEvalCache()
	// Drop stale fetcher from prior tests; singleton reuses it across package runs.
	ec.fetcher = nil
	ec.lastSumOfNewestSnapshotIDs = 0
	if err := ec.reloadMapCache(); err != nil {
		t.Fatalf("reloadMapCache: %v", err)
	}
	f := ec.GetByFlagKeyOrID(fixtureFlag.ID)
	require.NotNil(t, f)
	assert.Equal(t, f.ID, fixtureFlag.ID)
	assert.Equal(t, f.Tags[0].Value, fixtureFlag.Tags[0].Value)
}

func TestGetByTags(t *testing.T) {
	fixtureFlag := entity.GenFixtureFlag()
	db := entity.PopulateTestDB(fixtureFlag)

	tmpDB, dbErr := db.DB()
	if dbErr != nil {
		t.Errorf("Failed to get database")
	}

	defer tmpDB.Close()
	defer gostub.StubFunc(&getDB, db).Reset()

	ec := GetEvalCache()
	// Drop stale fetcher from prior tests; singleton reuses it across package runs.
	ec.fetcher = nil
	ec.lastSumOfNewestSnapshotIDs = 0
	if err := ec.reloadMapCache(); err != nil {
		t.Fatalf("reloadMapCache: %v", err)
	}

	tags := make([]string, len(fixtureFlag.Tags))
	for i, s := range fixtureFlag.Tags {
		tags[i] = s.Value
	}
	any := models.EvalContextFlagTagsOperatorANY
	all := models.EvalContextFlagTagsOperatorALL
	f := ec.GetByTags(tags, &any)
	assert.Len(t, f, 1)
	assert.Equal(t, f[0].ID, fixtureFlag.ID)
	assert.Equal(t, f[0].Tags[0].Value, fixtureFlag.Tags[0].Value)

	tags = make([]string, len(fixtureFlag.Tags)+1)
	for i, s := range fixtureFlag.Tags {
		tags[i] = s.Value
	}
	tags[len(tags)-1] = "tag3"

	f = ec.GetByTags(tags, &any)
	assert.Len(t, f, 1)

	var operator *string
	f = ec.GetByTags(tags, operator)
	assert.Len(t, f, 1)

	f = ec.GetByTags(tags, &all)
	assert.Len(t, f, 0)
}

// countingFetcher wraps an evalCacheFetcher and counts fetch calls.
type countingFetcher struct {
	wrapped evalCacheFetcher
	count   int
}

func (c *countingFetcher) fetch() ([]entity.Flag, error) {
	c.count++
	return c.wrapped.fetch()
}

// TestReloadMapCacheOutOfOrderCommit covers concurrent mutations on databases that
// assign snapshot IDs at insert time: the lower ID can commit after the higher one.
func TestReloadMapCacheOutOfOrderCommit(t *testing.T) {
	const (
		lowerSnapshotID  = uint(newestSnapshotIDsToSum + 10)
		higherSnapshotID = lowerSnapshotID + 1
	)

	commit := func(t *testing.T, db *gorm.DB, f *entity.Flag, snapshotID uint, description string) {
		t.Helper()
		snapshot := &entity.FlagSnapshot{FlagID: f.ID}
		snapshot.ID = snapshotID
		require.NoError(t, db.Create(snapshot).Error)
		require.NoError(t, db.Model(f).Updates(map[string]any{
			"description": description,
			"snapshot_id": snapshotID,
		}).Error)
	}

	for _, tc := range []struct {
		name     string
		sameFlag bool
	}{
		{name: "different flags", sameFlag: false},
		{name: "same flag", sameFlag: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, cleanup := handlerTestDB(t)
			defer cleanup()

			first := &entity.Flag{Key: "first"}
			second := &entity.Flag{Key: "second"}
			require.NoError(t, db.Create(first).Error)
			require.NoError(t, db.Create(second).Error)
			late := second
			if tc.sameFlag {
				late = first
			}

			spy := &countingFetcher{wrapped: &dbFetcher{db: db}}
			ec := &EvalCache{
				cache:          &cacheContainer{},
				refreshTimeout: time.Minute,
				fetcher:        spy,
			}

			// Fill the window, so the late commit displaces an older snapshot.
			for id := uint(1); id < lowerSnapshotID; id++ {
				older := &entity.FlagSnapshot{FlagID: first.ID}
				older.ID = id
				require.NoError(t, db.Create(older).Error)
			}
			commit(t, db, first, higherSnapshotID, "committed first")
			require.NoError(t, ec.reloadMapCache())

			commit(t, db, late, lowerSnapshotID, "committed late")
			require.NoError(t, ec.reloadMapCache())
			assert.Equal(t, "committed late", ec.GetByFlagKeyOrID(late.ID).Description)

			fetches := spy.count
			require.NoError(t, ec.reloadMapCache())
			assert.Equal(t, fetches, spy.count, "should short-circuit once caught up")
		})
	}
}

func TestReloadMapCacheShortCircuit(t *testing.T) {
	fixtureFlag := entity.GenFixtureFlag()
	db := entity.PopulateTestDB(fixtureFlag)

	tmpDB, dbErr := db.DB()
	if dbErr != nil {
		t.Fatalf("Failed to get database")
	}
	defer tmpDB.Close()
	defer gostub.StubFunc(&getDB, db).Reset()

	// Create an initial snapshot so MAX(id) > 0 and the short-circuit
	// guard (lastSumOfNewestSnapshotIDs > 0) can engage.
	entity.SaveFlagSnapshot(db, fixtureFlag.ID, "test",
		notification.OperationCreate, notification.ComponentFlag, fixtureFlag.ID, fixtureFlag.Key)

	ec := GetEvalCache()
	ec.lastSumOfNewestSnapshotIDs = 0

	// Set a spy fetcher to count how many times fetch is called.
	spy := &countingFetcher{wrapped: &dbFetcher{db: db}}
	ec.fetcher = spy

	// 1st call: must fetch (no prior MAX id tracked).
	err := ec.reloadMapCache()
	assert.NoError(t, err)
	assert.Equal(t, 1, spy.count, "first call should fetch full data")
	assert.Greater(t, ec.lastSumOfNewestSnapshotIDs, uint64(0), "should track the sum of newest snapshot IDs")

	// 2nd call: must short-circuit (no new snapshot created).
	err = ec.reloadMapCache()
	assert.NoError(t, err)
	assert.Equal(t, 1, spy.count, "second call should short-circuit")

	// Create another snapshot to simulate a mutation via the API.
	entity.SaveFlagSnapshot(db, fixtureFlag.ID, "test",
		notification.OperationUpdate, notification.ComponentFlag, fixtureFlag.ID, fixtureFlag.Key)

	// 3rd call: must fetch again (new snapshot invalidated the cache).
	err = ec.reloadMapCache()
	assert.NoError(t, err)
	assert.Equal(t, 2, spy.count, "third call should fetch (new snapshot)")
}
