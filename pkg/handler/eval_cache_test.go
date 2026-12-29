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
	ec.cache.Store(nil)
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
	ec.cache.Store(nil)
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
	// guard (snapshotSum > 0) can engage.
	entity.SaveFlagSnapshot(db, fixtureFlag.ID, "test",
		notification.OperationCreate, notification.ComponentFlag, fixtureFlag.ID, fixtureFlag.Key)

	ec := GetEvalCache()
	ec.cache.Store(nil)

	// Set a spy fetcher to count how many times fetch is called.
	spy := &countingFetcher{wrapped: &dbFetcher{db: db}}
	ec.fetcher = spy

	// 1st call: must fetch (no prior MAX id tracked).
	err := ec.reloadMapCache()
	assert.NoError(t, err)
	assert.Equal(t, 1, spy.count, "first call should fetch full data")
	assert.Greater(t, ec.loadCache().snapshotSum, uint64(0), "should track the sum of newest snapshot IDs")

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

func TestGetByFlagKeyOrID_NumericKeys(t *testing.T) {
	fByID := GenFixtureFlagWithTags(123, "flag_a", true, nil)
	fByNumericKey := GenFixtureFlagWithTags(456, "123", true, nil)
	fKey777 := GenFixtureFlagWithTags(457, "777", true, nil)

	ec := GenFixtureEvalCacheWithFlags([]entity.Flag{fByID, fByNumericKey, fKey777})
	defer gostub.StubFunc(&GetEvalCache, ec).Reset()

	// Numeric FlagKey matches ID first (parity with GetByFlagKeyOrID / exposure).
	got := LookupFlag(models.EvalContext{FlagKey: "123"})
	require.NotNil(t, got)
	assert.Equal(t, fByID.ID, got.ID)
	assert.Equal(t, fByID.ID, ec.GetByFlagKeyOrID("123").ID)

	// Non-existent FlagID falls back to a flag whose key is that number.
	got = LookupFlag(models.EvalContext{FlagID: 777})
	require.NotNil(t, got)
	assert.Equal(t, fKey777.ID, got.ID)
	assert.Equal(t, fKey777.ID, ec.GetByFlagKeyOrID(int64(777)).ID)

	// Non-canonical numeric string with leading zero does not match ID 123.
	assert.Nil(t, LookupFlag(models.EvalContext{FlagKey: "0123"}))
	assert.Nil(t, ec.GetByFlagKeyOrID("0123"))
}

func TestGetByTags_ALLOverlapping(t *testing.T) {
	t.Parallel()
	ec := GenFixtureEvalCacheWithFlags([]entity.Flag{
		GenFixtureFlagWithTags(1, "f1", true, []string{"a", "b"}),
		GenFixtureFlagWithTags(2, "f2", true, []string{"a", "b", "c"}),
		GenFixtureFlagWithTags(3, "f3", true, []string{"b", "c"}),
		GenFixtureFlagWithTags(4, "f4", true, []string{"a", "c"}),
	})

	all := models.EvalContextFlagTagsOperatorALL
	got := ec.GetByTags([]string{"a", "b", "c"}, &all)
	require.Len(t, got, 1)
	assert.Equal(t, uint(2), got[0].ID)

	gotAB := ec.GetByTags([]string{"a", "b"}, &all)
	require.Len(t, gotAB, 2)
	assert.ElementsMatch(t, []uint{1, 2}, []uint{gotAB[0].ID, gotAB[1].ID})
}
