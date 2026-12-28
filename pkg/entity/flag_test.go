package entity

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFlagPrepareEvaluation(t *testing.T) {
	t.Parallel()
	t.Run("happy code path", func(t *testing.T) {
		f := GenFixtureFlag()
		assert.NoError(t, f.PrepareEvaluation())
		assert.NotNil(t, f.FlagEvaluation.VariantsMap)
		assert.NotNil(t, f.Tags)
	})
}

func TestFlagPreload(t *testing.T) {
	t.Parallel()
	t.Run("happy code path", func(t *testing.T) {
		f := GenFixtureFlag()
		db := PopulateTestDB(f)

		tmpDB, dbErr := db.DB()
		if dbErr != nil {
			t.Errorf("Failed to get database")
		}

		defer tmpDB.Close()

		err := f.Preload(db)
		assert.NoError(t, err)
	})
}

func TestFlagPreloadTags(t *testing.T) {
	t.Parallel()
	t.Run("happy code path", func(t *testing.T) {
		f := GenFixtureFlag()
		db := PopulateTestDB(f)

		tmpDB, dbErr := db.DB()
		if dbErr != nil {
			t.Errorf("Failed to get database")
		}

		defer tmpDB.Close()

		err := f.PreloadTags(db)
		assert.NoError(t, err)
	})
}

func TestCreateFlagKey(t *testing.T) {
	t.Parallel()
	t.Run("happy code path", func(t *testing.T) {
		key, err := CreateFlagKey("")
		assert.NoError(t, err)
		assert.NotZero(t, key)
	})

	t.Run("invalid key", func(t *testing.T) {
		key, err := CreateFlagKey(" spaces in key are not allowed 1-2-3")
		assert.Error(t, err)
		assert.Zero(t, key)
	})
}

func TestCreateFlagEntityType(t *testing.T) {
	t.Parallel()
	t.Run("happy code path", func(t *testing.T) {
		f := GenFixtureFlag()
		db := PopulateTestDB(f)

		err := CreateFlagEntityType(db, "")
		assert.NoError(t, err)
	})

	t.Run("invalid key", func(t *testing.T) {
		f := GenFixtureFlag()
		db := PopulateTestDB(f)

		err := CreateFlagEntityType(db, " spaces in key are not allowed 123-invalid-key")
		assert.Error(t, err)
	})
}

func TestFlagHashIsPreparedForEvaluation(t *testing.T) {
	t.Parallel()
	for _, hash := range []string{"", FlagHashCRC32, FlagHashSHA256} {
		f := GenFixtureFlag()
		f.Hash = hash
		require.NoError(t, f.PrepareEvaluation())
		assert.Equal(t, hash, f.Segments[0].SegmentEvaluation.DistributionArray.Hash)
	}
	f := Flag{Key: "k", Hash: "sha-256"}
	assert.ErrorContains(t, f.PrepareEvaluation(), `flag "k": unknown hash "sha-256"`)
}

func TestFlagHashMigration(t *testing.T) {
	t.Parallel()
	db := NewTestDB()
	require.NoError(t, db.Migrator().DropColumn(&Flag{}, "Hash"))
	require.NoError(t, db.Omit("Hash").Create(&Flag{Key: "old"}).Error)

	require.NoError(t, db.AutoMigrate(AutoMigrateTables...))
	f := Flag{}
	require.NoError(t, db.Where("hash IS NULL").First(&f).Error)
	assert.Empty(t, f.Hash)
}

func TestFlagHashIsNeverUpdated(t *testing.T) {
	t.Parallel()
	for hash, other := range map[string]string{"": FlagHashSHA256, FlagHashSHA256: ""} {
		db := NewTestDB()
		f := Flag{Key: "k", Hash: hash}
		require.NoError(t, db.Create(&f).Error)

		f.Hash, f.Notes = other, "saved"
		require.NoError(t, db.Save(&f).Error)
		require.NoError(t, db.Model(&f).Updates(map[string]any{"hash": other, "description": "updated"}).Error)

		got := Flag{}
		require.NoError(t, db.First(&got, f.ID).Error)
		assert.Equal(t, []string{hash, "saved", "updated"}, []string{got.Hash, got.Notes, got.Description})
	}
}
