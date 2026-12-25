package handler

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"

	"github.com/dchest/uniuri"
	"github.com/openflagr/flagr/pkg/config"
	"github.com/openflagr/flagr/pkg/entity"
	"github.com/openflagr/flagr/pkg/util"
	"github.com/openflagr/flagr/swagger_gen/models"
	"github.com/openflagr/flagr/swagger_gen/restapi/operations/evaluation"
	"github.com/prashantv/gostub"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestEvalSegment(t *testing.T) {
	t.Parallel()
	t.Run("test empty evalContext", func(t *testing.T) {
		t.Parallel()
		s := entity.GenFixtureSegment()
		vID, log, evalNextSegment := evalSegment(models.EvalContext{}, s)

		assert.Nil(t, vID)
		assert.Nil(t, log)
		assert.True(t, evalNextSegment)
	})

	t.Run("test happy code path", func(t *testing.T) {
		t.Parallel()
		s := entity.GenFixtureSegment()
		s.RolloutPercent = uint(100)
		vID, log, evalNextSegment := evalSegment(models.EvalContext{
			EnableDebug:   true,
			EntityContext: map[string]any{"dl_state": "CA"},
			EntityID:      "entityID1",
			EntityType:    "entityType1",
			FlagID:        int64(100),
		}, s)

		assert.NotNil(t, vID)
		assert.NotEmpty(t, log)
		assert.False(t, evalNextSegment)
	})

	t.Run("test constraint evaluation error", func(t *testing.T) {
		t.Parallel()
		s := entity.GenFixtureSegment()
		s.RolloutPercent = uint(100)
		vID, log, evalNextSegment := evalSegment(models.EvalContext{
			EnableDebug:   true,
			EntityContext: map[string]any{},
			EntityID:      "entityID1",
			EntityType:    "entityType1",
			FlagID:        int64(100),
		}, s)

		assert.Nil(t, vID)
		assert.NotEmpty(t, log)
		assert.True(t, evalNextSegment)
	})

	t.Run("test constraint not match", func(t *testing.T) {
		t.Parallel()
		s := entity.GenFixtureSegment()
		s.RolloutPercent = uint(100)
		vID, log, evalNextSegment := evalSegment(models.EvalContext{
			EnableDebug:   true,
			EntityContext: map[string]any{"dl_state": "NY"},
			EntityID:      "entityID1",
			EntityType:    "entityType1",
			FlagID:        int64(100),
		}, s)

		assert.Nil(t, vID)
		assert.NotEmpty(t, log)
		assert.True(t, evalNextSegment)
	})

	t.Run("test evalContext wrong format", func(t *testing.T) {
		t.Parallel()
		s := entity.GenFixtureSegment()
		s.RolloutPercent = uint(100)
		vID, log, evalNextSegment := evalSegment(models.EvalContext{
			EnableDebug:   true,
			EntityContext: nil,
			EntityID:      "entityID1",
			EntityType:    "entityType1",
			FlagID:        int64(100),
		}, s)

		assert.Nil(t, vID)
		assert.NotEmpty(t, log)
		assert.True(t, evalNextSegment)
	})

	t.Run("test float comparison - 9990403>=9990404 evals to be false", func(t *testing.T) {
		t.Parallel()
		s := entity.GenFixtureSegment()
		s.RolloutPercent = uint(100)
		s.Constraints = []entity.Constraint{
			{
				Model:     gorm.Model{ID: 500},
				SegmentID: 200,
				Property:  "foo",
				Operator:  models.ConstraintOperatorGTE,
				Value:     `9990404`,
			},
		}
		s.PrepareEvaluation()

		vID, log, evalNextSegment := evalSegment(models.EvalContext{
			EnableDebug:   true,
			EntityContext: map[string]any{"foo": float64(9990403)},
			EntityID:      "entityID1",
			EntityType:    "entityType1",
			FlagID:        int64(100),
		}, s)

		assert.Nil(t, vID)
		assert.NotZero(t, log)
		assert.True(t, evalNextSegment)
	})

	t.Run("test float comparison - 9990404>=9990403 evals to be true", func(t *testing.T) {
		t.Parallel()
		s := entity.GenFixtureSegment()
		s.RolloutPercent = uint(100)
		s.Constraints = []entity.Constraint{
			{
				Model:     gorm.Model{ID: 500},
				SegmentID: 200,
				Property:  "foo",
				Operator:  models.ConstraintOperatorGTE,
				Value:     `9990403`,
			},
		}
		s.PrepareEvaluation()

		vID, log, evalNextSegment := evalSegment(models.EvalContext{
			EnableDebug:   true,
			EntityContext: map[string]any{"foo": float64(9990404)},
			EntityID:      "entityID1",
			EntityType:    "entityType1",
			FlagID:        int64(100),
		}, s)

		assert.NotZero(t, vID)
		assert.NotZero(t, log)
		assert.False(t, evalNextSegment)
	})
}

func TestEvalSegment_NestedEntityContext(t *testing.T) {
	t.Parallel()
	t.Run("nested dotted path constraint matches nested entity context", func(t *testing.T) {
		t.Parallel()
		s := entity.GenFixtureSegment()
		s.Constraints = []entity.Constraint{
			{
				Property: "user.name",
				Operator: models.ConstraintOperatorEQ,
				Value:    `"Alice"`,
			},
			{
				Property: "user.age",
				Operator: models.ConstraintOperatorGT,
				Value:    "18",
			},
		}
		s.PrepareEvaluation()

		vID, log, evalNextSegment := evalSegment(models.EvalContext{
			EnableDebug: true,
			EntityContext: map[string]any{
				"user": map[string]any{
					"name": "Alice",
					"age":  float64(25),
				},
			},
			EntityID:   "entityID1",
			EntityType: "entityType1",
			FlagID:     int64(100),
		}, s)

		assert.NotNil(t, vID)
		assert.NotEmpty(t, log)
		assert.False(t, evalNextSegment)
	})

	t.Run("nested dotted path constraint no match", func(t *testing.T) {
		t.Parallel()
		s := entity.GenFixtureSegment()
		s.Constraints = []entity.Constraint{
			{
				Property: "user.name",
				Operator: models.ConstraintOperatorEQ,
				Value:    `"Alice"`,
			},
		}
		s.PrepareEvaluation()

		vID, log, evalNextSegment := evalSegment(models.EvalContext{
			EnableDebug:   true,
			EntityContext: map[string]any{"user": map[string]any{"name": "Bob"}},
			EntityID:      "entityID1",
			EntityType:    "entityType1",
			FlagID:        int64(100),
		}, s)

		assert.Nil(t, vID)
		assert.NotEmpty(t, log)
		assert.True(t, evalNextSegment)
	})

	t.Run("nested array index constraint matches", func(t *testing.T) {
		t.Parallel()
		s := entity.GenFixtureSegment()
		s.Constraints = []entity.Constraint{
			{
				Property: "roles[0]",
				Operator: models.ConstraintOperatorEQ,
				Value:    `"admin"`,
			},
		}
		s.PrepareEvaluation()

		vID, log, evalNextSegment := evalSegment(models.EvalContext{
			EnableDebug:   true,
			EntityContext: map[string]any{"roles": []any{"admin", "editor"}},
			EntityID:      "entityID1",
			EntityType:    "entityType1",
			FlagID:        int64(100),
		}, s)

		assert.NotNil(t, vID)
		assert.NotEmpty(t, log)
		assert.False(t, evalNextSegment)
	})

	t.Run("nested chained path (array + dot) matches", func(t *testing.T) {
		t.Parallel()
		s := entity.GenFixtureSegment()
		s.Constraints = []entity.Constraint{
			{
				Property: "users[0].tier",
				Operator: models.ConstraintOperatorIN,
				Value:    `["premium", "enterprise"]`,
			},
		}
		s.PrepareEvaluation()

		vID, log, evalNextSegment := evalSegment(models.EvalContext{
			EnableDebug: true,
			EntityContext: map[string]any{
				"users": []any{
					map[string]any{"tier": "premium"},
				},
			},
			EntityID:   "entityID1",
			EntityType: "entityType1",
			FlagID:     int64(100),
		}, s)

		assert.NotNil(t, vID)
		assert.NotEmpty(t, log)
		assert.False(t, evalNextSegment)
	})

	t.Run("nested path with missing key errors gracefully", func(t *testing.T) {
		t.Parallel()
		s := entity.GenFixtureSegment()
		s.Constraints = []entity.Constraint{
			{
				Property: "user.missing_field",
				Operator: models.ConstraintOperatorEQ,
				Value:    `"value"`,
			},
		}
		s.PrepareEvaluation()

		// When a nested key is missing, the constraint evaluation should error
		// and the segment should not match (evalNextSegment = true means try next)
		vID, log, evalNextSegment := evalSegment(models.EvalContext{
			EnableDebug:   true,
			EntityContext: map[string]any{"user": map[string]any{"name": "Alice"}},
			EntityID:      "entityID1",
			EntityType:    "entityType1",
			FlagID:        int64(100),
		}, s)

		assert.Nil(t, vID)
		assert.NotEmpty(t, log)
		assert.True(t, evalNextSegment)
	})
}

func TestEvalSegment_MultiConstraintShortCircuitAndErrors(t *testing.T) {
	t.Parallel()

	const (
		rolloutFull = uint(100)
		flagID      = int64(100)
	)

	t.Run("short-circuits before missing key in later constraint", func(t *testing.T) {
		t.Parallel()
		s := entity.GenFixtureSegment()
		s.RolloutPercent = rolloutFull
		s.Constraints = []entity.Constraint{
			{
				Property: "country",
				Operator: models.ConstraintOperatorEQ,
				Value:    `"US"`,
			},
			{
				Property: "user.missing_field",
				Operator: models.ConstraintOperatorGT,
				Value:    "10",
			},
		}
		require.NoError(t, s.PrepareEvaluation())

		vID, log, evalNextSegment := evalSegment(models.EvalContext{
			EnableDebug:   true,
			EntityContext: map[string]any{"country": "CA"},
			EntityID:      "entityID1",
			EntityType:    "entityType1",
			FlagID:        flagID,
		}, s)

		assert.Nil(t, vID)
		assert.True(t, evalNextSegment)
		require.NotNil(t, log)
		assert.Contains(t, log.Msg, "constraint not match")
	})

	t.Run("null and type mismatch values fall through to next segment", func(t *testing.T) {
		t.Parallel()
		s := entity.GenFixtureSegment()
		s.RolloutPercent = rolloutFull
		s.Constraints = []entity.Constraint{
			{
				Property: "user.age",
				Operator: models.ConstraintOperatorGTE,
				Value:    "18",
			},
		}
		require.NoError(t, s.PrepareEvaluation())

		badContexts := []map[string]any{
			{"user": map[string]any{"age": nil}},
			{"user": map[string]any{"age": "eighteen"}},
			{"user": nil},
		}
		for _, ctx := range badContexts {
			vID, log, evalNextSegment := evalSegment(models.EvalContext{
				EnableDebug:   true,
				EntityContext: ctx,
				EntityID:      "entityID1",
				EntityType:    "entityType1",
				FlagID:        flagID,
			}, s)

			assert.Nil(t, vID)
			assert.True(t, evalNextSegment)
			require.NotNil(t, log)
			assert.NotEmpty(t, log.Msg)
		}
	})
}

func TestEvalSegment_ConcurrentSafety(t *testing.T) {
	t.Parallel()

	const (
		rolloutFull     = uint(100)
		flagID          = int64(100)
		largeNumListLen = 20
		numWorkers      = 16
		itersPerWorker  = 100
		matchingBucket  = 17
		nonMatchBucket  = 999
		numScenarios    = 3
	)

	nums := make([]string, largeNumListLen)
	for i := 0; i < largeNumListLen; i++ {
		nums[i] = fmt.Sprintf("%d", i)
	}
	largeNumList := "[" + strings.Join(nums, ", ") + "]"

	s := entity.GenFixtureSegment()
	s.RolloutPercent = rolloutFull
	s.Constraints = []entity.Constraint{
		{
			Property: "user.tier",
			Operator: models.ConstraintOperatorIN,
			Value:    `["pro", "enterprise"]`,
		},
		{
			Property: "bucket_id",
			Operator: models.ConstraintOperatorIN,
			Value:    largeNumList,
		},
		{
			Property: "items[-1].tag_name",
			Operator: models.ConstraintOperatorEQ,
			Value:    `"beta"`,
		},
		{
			Property: "x-tenant-id",
			Operator: models.ConstraintOperatorEQ,
			Value:    `"acme"`,
		},
		{
			Property: "@@code",
			Operator: models.ConstraintOperatorEREG,
			Value:    `"^OK-\d+$"`,
		},
	}
	require.NoError(t, s.PrepareEvaluation())

	var wg sync.WaitGroup
	wg.Add(numWorkers)
	for w := 0; w < numWorkers; w++ {
		workerID := w
		go func() {
			defer wg.Done()
			for i := 0; i < itersPerWorker; i++ {
				entityID := fmt.Sprintf("worker-%d-iter-%d", workerID, i)
				switch (workerID + i) % numScenarios {
				case 0:
					vID, _, evalNext := evalSegment(models.EvalContext{
						EntityContext: map[string]any{
							"user":        map[string]any{"tier": "pro"},
							"bucket_id":   float64(matchingBucket),
							"items":       []any{map[string]any{"tag_name": "alpha"}, map[string]any{"tag_name": "beta"}},
							"x-tenant-id": "acme",
							"@@code":      "OK-42",
						},
						EntityID:   entityID,
						EntityType: "user",
						FlagID:     flagID,
					}, s)
					assert.NotNil(t, vID)
					assert.False(t, evalNext)
				case 1:
					vID, _, evalNext := evalSegment(models.EvalContext{
						EntityContext: map[string]any{
							"user":        map[string]any{"tier": "pro"},
							"bucket_id":   float64(nonMatchBucket),
							"items":       []any{map[string]any{"tag_name": "beta"}},
							"x-tenant-id": "acme",
							"@@code":      "OK-42",
						},
						EntityID:   entityID,
						EntityType: "user",
						FlagID:     flagID,
					}, s)
					assert.Nil(t, vID)
					assert.True(t, evalNext)
				default:
					vID, _, evalNext := evalSegment(models.EvalContext{
						EntityContext: map[string]any{
							"user":      map[string]any{"tier": "pro"},
							"bucket_id": "wrong-type",
						},
						EntityID:   entityID,
						EntityType: "user",
						FlagID:     flagID,
					}, s)
					assert.Nil(t, vID)
					assert.True(t, evalNext)
				}
			}
		}()
	}
	wg.Wait()
}

func TestBlankResult_RecordSource(t *testing.T) {
	t.Parallel()
	f := entity.GenFixtureFlag()
	r := BlankResult(&f, models.EvalContext{EntityID: "e1"}, "msg")
	assert.Equal(t, models.EvalResultRecordSourceEvaluation, r.RecordSource)
}

func TestBlankResult_DataRecordsEnabled(t *testing.T) {
	t.Parallel()
	t.Run("flag with data records enabled", func(t *testing.T) {
		t.Parallel()
		f := entity.GenFixtureFlag()
		f.DataRecordsEnabled = true
		r := BlankResult(&f, models.EvalContext{EntityID: "e1"}, "")
		assert.True(t, r.DataRecordsEnabled)
	})

	t.Run("flag with data records disabled", func(t *testing.T) {
		t.Parallel()
		f := entity.GenFixtureFlag()
		f.DataRecordsEnabled = false
		r := BlankResult(&f, models.EvalContext{EntityID: "e1"}, "")
		assert.False(t, r.DataRecordsEnabled)
	})

	t.Run("nil flag defaults to false", func(t *testing.T) {
		t.Parallel()
		r := BlankResult(nil, models.EvalContext{EntityID: "e1"}, "")
		assert.False(t, r.DataRecordsEnabled)
	})
}

func TestLogEvalResult_AsyncRecordEvaluationSource(t *testing.T) {
	defer gostub.Stub(&config.Config.RecorderEnabled, true).Reset()
	defer gostub.Stub(&config.Config.RecorderType, []string{}).Reset()
	GetDataRecorder()

	mock := &mockRecorder{}
	prev := singletonDataRecorder
	singletonDataRecorder = fanOutRecorder{mock}
	defer func() { singletonDataRecorder = prev }()

	ec := GenFixtureEvalCache()
	flag := ec.GetByFlagKeyOrID(int64(100))
	flag.DataRecordsEnabled = true
	defer gostub.StubFunc(&GetEvalCache, ec).Reset()

	r := EvalFlag(models.EvalContext{
		EntityID:      "e1",
		FlagID:        int64(100),
		EntityContext: map[string]any{"dl_state": "CA"},
	})
	if !assert.NotNil(t, r) {
		return
	}
	assert.Equal(t, models.EvalResultRecordSourceEvaluation, r.RecordSource)

	if assert.Len(t, mock.calls, 1) {
		assert.Equal(t, models.EvalResultRecordSourceEvaluation, mock.calls[0].RecordSource)
	}
}

func TestEvalFlag(t *testing.T) {
	defer gostub.StubFunc(&logEvalResult).Reset()

	t.Run("test empty evalContext", func(t *testing.T) {
		defer gostub.StubFunc(&GetEvalCache, GenFixtureEvalCache()).Reset()
		result := EvalFlag(models.EvalContext{FlagID: int64(100)})
		assert.Zero(t, result.VariantID)
		assert.NotZero(t, result.FlagID)
		assert.NotEmpty(t, result.EvalContext.EntityID)
	})

	t.Run("test happy code path", func(t *testing.T) {
		defer gostub.StubFunc(&GetEvalCache, GenFixtureEvalCache()).Reset()
		result := EvalFlag(models.EvalContext{
			EnableDebug:   true,
			EntityContext: map[string]any{"dl_state": "CA"},
			EntityID:      "entityID1",
			EntityType:    "entityType1",
			FlagID:        int64(100),
		})
		assert.NotNil(t, result)
		assert.NotZero(t, result.VariantID)
		assert.NotEmpty(t, result.FlagTags)
		assert.Len(t, result.FlagTags, 2)
		assert.Contains(t, result.FlagTags, "tag1")
		assert.Contains(t, result.FlagTags, "tag2")
		assert.Equal(t, models.EvalResultRecordSourceEvaluation, result.RecordSource)
	})

	t.Run("test happy code path with flagKey", func(t *testing.T) {
		defer gostub.StubFunc(&GetEvalCache, GenFixtureEvalCache()).Reset()
		result := EvalFlag(models.EvalContext{
			EnableDebug:   true,
			EntityContext: map[string]any{"dl_state": "CA"},
			EntityID:      "entityID1",
			EntityType:    "entityType1",
			FlagKey:       "flag_key_100",
		})
		assert.NotNil(t, result)
		assert.NotZero(t, result.VariantID)
	})

	t.Run("test happy code path with flagKey", func(t *testing.T) {
		defer gostub.StubFunc(&GetEvalCache, GenFixtureEvalCache()).Reset()
		result := EvalFlag(models.EvalContext{
			EnableDebug:   true,
			EntityContext: map[string]any{"dl_state": "CA"},
			EntityID:      "entityID1",
			EntityType:    "entityType1",
			FlagKey:       "flag_key_100",
		})
		assert.NotNil(t, result)
		assert.NotZero(t, result.VariantID)
	})

	t.Run("test happy code path with multiple constraints", func(t *testing.T) {
		f := entity.GenFixtureFlag()
		f.Segments[0].Constraints = []entity.Constraint{
			{
				Model:     gorm.Model{ID: 500},
				SegmentID: 200,
				Property:  "dl_state",
				Operator:  models.ConstraintOperatorEQ,
				Value:     `"CA"`,
			},
			{
				Model:     gorm.Model{ID: 501},
				SegmentID: 200,
				Property:  "state",
				Operator:  models.ConstraintOperatorEQ,
				Value:     `{dl_state}`,
			},
			{
				Model:     gorm.Model{ID: 502},
				SegmentID: 200,
				Property:  "rate",
				Operator:  models.ConstraintOperatorGT,
				Value:     `1000`,
			},
			{
				Model:     gorm.Model{ID: 503},
				SegmentID: 200,
				Property:  "city-name",
				Operator:  models.ConstraintOperatorEQ,
				Value:     `"SF"`,
			},
		}
		f.PrepareEvaluation()
		ec := &EvalCache{
			cache: &cacheContainer{idCache: map[string]*entity.Flag{"100": &f}},
		}
		defer gostub.StubFunc(&GetEvalCache, ec).Reset()
		result := EvalFlag(models.EvalContext{
			EnableDebug: true,
			EntityContext: map[string]any{
				"dl_state":  "CA",
				"state":     "CA",
				"rate":      2000,
				"city-name": "SF",
			},
			EntityID:   "entityID1",
			EntityType: "entityType1",
			FlagID:     int64(100),
		})
		assert.NotNil(t, result)
		assert.NotZero(t, result.VariantID)
	})

	t.Run("test multiple segments with the first segment 0% rollout", func(t *testing.T) {
		f := entity.GenFixtureFlag()
		f.Segments = append(f.Segments, entity.GenFixtureSegment())
		f.Segments[0].Constraints = []entity.Constraint{}
		f.Segments[0].RolloutPercent = uint(0)

		f.PrepareEvaluation()
		ec := &EvalCache{
			cache: &cacheContainer{idCache: map[string]*entity.Flag{"100": &f}},
		}
		defer gostub.StubFunc(&GetEvalCache, ec).Reset()
		result := EvalFlag(models.EvalContext{
			EnableDebug:   true,
			EntityContext: map[string]any{"dl_state": "CA", "state": "CA", "rate": 2000},
			EntityID:      "entityID1",
			EntityType:    "entityType1",
			FlagID:        int64(100),
		})
		assert.NotNil(t, result)
		assert.Zero(t, result.VariantID)
	})

	t.Run("test no match path with multiple constraints", func(t *testing.T) {
		f := entity.GenFixtureFlag()
		f.Segments[0].Constraints = []entity.Constraint{
			{
				Model:     gorm.Model{ID: 500},
				SegmentID: 200,
				Property:  "dl_state",
				Operator:  models.ConstraintOperatorEQ,
				Value:     `"CA"`,
			},
			{
				Model:     gorm.Model{ID: 500},
				SegmentID: 200,
				Property:  "state",
				Operator:  models.ConstraintOperatorEQ,
				Value:     `{dl_state}`,
			},
		}
		f.PrepareEvaluation()

		ec := &EvalCache{
			cache: &cacheContainer{idCache: map[string]*entity.Flag{"100": &f}},
		}
		defer gostub.StubFunc(&GetEvalCache, ec).Reset()
		result := EvalFlag(models.EvalContext{
			EnableDebug:   true,
			EntityContext: map[string]any{"dl_state": "CA", "state": "NY"},
			EntityID:      "entityID1",
			EntityType:    "entityType1",
			FlagID:        int64(100),
		})
		assert.NotNil(t, result)
		assert.Zero(t, result.VariantID)
	})

	t.Run("segmentID is zero when no segment matches", func(t *testing.T) {
		f := entity.GenFixtureFlag()
		// Segment has constraint dl_state == "CA"
		f.PrepareEvaluation()
		ec := &EvalCache{
			cache: &cacheContainer{idCache: map[string]*entity.Flag{"100": &f}},
		}
		defer gostub.StubFunc(&GetEvalCache, ec).Reset()
		result := EvalFlag(models.EvalContext{
			EnableDebug:   true,
			EntityContext: map[string]any{"dl_state": "NY"},
			EntityID:      "entityID1",
			EntityType:    "entityType1",
			FlagID:        int64(100),
		})
		assert.NotNil(t, result)
		assert.Zero(t, result.VariantID)
		assert.Zero(t, result.SegmentID, "segmentID should be 0 when no segment matches")
	})

	t.Run("segmentID is set when a segment matches", func(t *testing.T) {
		f := entity.GenFixtureFlag()
		f.PrepareEvaluation()
		ec := &EvalCache{
			cache: &cacheContainer{idCache: map[string]*entity.Flag{"100": &f}},
		}
		defer gostub.StubFunc(&GetEvalCache, ec).Reset()
		result := EvalFlag(models.EvalContext{
			EnableDebug:   true,
			EntityContext: map[string]any{"dl_state": "CA"},
			EntityID:      "entityID1",
			EntityType:    "entityType1",
			FlagID:        int64(100),
		})
		assert.NotNil(t, result)
		assert.NotZero(t, result.VariantID)
		assert.Equal(t, int64(200), result.SegmentID, "segmentID should be the matched segment's ID")
	})

	t.Run("test enabled=false", func(t *testing.T) {
		f := entity.GenFixtureFlag()
		f.Enabled = false
		ec := &EvalCache{
			cache: &cacheContainer{idCache: map[string]*entity.Flag{"100": &f}},
		}
		defer gostub.StubFunc(&GetEvalCache, ec).Reset()
		result := EvalFlag(models.EvalContext{
			EnableDebug:   true,
			EntityContext: map[string]any{"dl_state": "CA"},
			EntityID:      "entityID1",
			EntityType:    "entityType1",
			FlagID:        int64(100),
		})
		assert.NotNil(t, result)
		assert.Zero(t, result.VariantID)
	})

	t.Run("test entityType override", func(t *testing.T) {
		t.Run("empty entityType case", func(t *testing.T) {
			f := entity.GenFixtureFlag()
			f.EntityType = ""
			ec := &EvalCache{
				cache: &cacheContainer{idCache: map[string]*entity.Flag{"100": &f}},
			}
			defer gostub.StubFunc(&GetEvalCache, ec).Reset()
			result := EvalFlag(models.EvalContext{
				EnableDebug:   true,
				EntityContext: map[string]any{"dl_state": "CA"},
				EntityID:      "entityID1",
				EntityType:    "entityType1",
				FlagID:        int64(100),
			})
			assert.NotNil(t, result)
			assert.NotZero(t, result.VariantID)
			assert.Equal(t, "entityType1", result.EvalContext.EntityType)
		})
		t.Run("override case", func(t *testing.T) {
			f := entity.GenFixtureFlag()
			f.EntityType = "some_entity_type"
			ec := &EvalCache{
				cache: &cacheContainer{idCache: map[string]*entity.Flag{"100": &f}},
			}
			defer gostub.StubFunc(&GetEvalCache, ec).Reset()
			result := EvalFlag(models.EvalContext{
				EnableDebug:   true,
				EntityContext: map[string]any{"dl_state": "CA"},
				EntityID:      "entityID1",
				EntityType:    "entityType1",
				FlagID:        int64(100),
			})
			assert.NotNil(t, result)
			assert.NotZero(t, result.VariantID)
			assert.NotEqual(t, "entityType1", result.EvalContext.EntityType)
			assert.Equal(t, "some_entity_type", result.EvalContext.EntityType)
		})
	})
}

func TestEvalFlagDistribution(t *testing.T) {
	defer gostub.StubFunc(&GetEvalCache, GenFixtureEvalCache()).Reset()

	// vID1 and vID2 are the variants generated from GenFixtureEvalCache
	vID1, vID2 := int64(300), int64(301)

	// we are testing the `num` cases with the relative distribution differences between the two variants
	// in this case, we set it to be 0.5% of 1e6 samples
	num, threshold := int(1e6), 0.005

	t.Run("test distribution on integers", func(t *testing.T) {
		cnt := make(map[int64]int)
		for i := range num {
			result := EvalFlag(models.EvalContext{
				EnableDebug:   false,
				EntityContext: map[string]any{"dl_state": "CA"},
				EntityID:      fmt.Sprintf("%d", i),
				EntityType:    "entityType1",
				FlagID:        int64(100),
			})
			cnt[result.VariantID]++
		}
		assert.Len(t, cnt, 2)
		assert.Less(t,
			math.Abs(float64(cnt[vID1]-cnt[vID2])/float64(cnt[vID1]+cnt[vID2])),
			threshold,
			"Expected distribution to be uniform",
		)
	})

	t.Run("test distribution on secure random key generator", func(t *testing.T) {
		cnt := make(map[int64]int)
		for range num {
			result := EvalFlag(models.EvalContext{
				EnableDebug:   false,
				EntityContext: map[string]any{"dl_state": "CA"},
				EntityID:      util.NewSecureRandomKey(),
				EntityType:    "entityType1",
				FlagID:        int64(100),
			})
			cnt[result.VariantID]++
		}
		assert.Len(t, cnt, 2)
		assert.Less(t,
			math.Abs(float64(cnt[vID1]-cnt[vID2])/float64(cnt[vID1]+cnt[vID2])),
			threshold,
			"Expected distribution to be uniform",
		)
	})

	t.Run("test distribution on uuid", func(t *testing.T) {
		cnt := make(map[int64]int)
		for range num {
			result := EvalFlag(models.EvalContext{
				EnableDebug:   false,
				EntityContext: map[string]any{"dl_state": "CA"},
				EntityID:      uniuri.NewLen(uniuri.UUIDLen),
				EntityType:    "entityType1",
				FlagID:        int64(100),
			})
			cnt[result.VariantID]++
		}
		assert.Len(t, cnt, 2)
		assert.Less(t,
			math.Abs(float64(cnt[vID1]-cnt[vID2])/float64(cnt[vID1]+cnt[vID2])),
			threshold,
			"Expected distribution to be uniform",
		)
	})

	t.Run("test distribution on random string + int", func(t *testing.T) {
		cnt := make(map[int64]int)
		for i := range num {
			result := EvalFlag(models.EvalContext{
				EnableDebug:   false,
				EntityContext: map[string]any{"dl_state": "CA"},
				EntityID:      fmt.Sprintf("random_int%d%s", i, util.NewSecureRandomKey()),
				EntityType:    "entityType1",
				FlagID:        int64(100),
			})
			cnt[result.VariantID]++
		}
		assert.Len(t, cnt, 2)
		assert.Less(t,
			math.Abs(float64(cnt[vID1]-cnt[vID2])/float64(cnt[vID1]+cnt[vID2])),
			threshold,
			"Expected distribution to be uniform",
		)
	})
}

func TestEvalFlagsByTags(t *testing.T) {
	defer gostub.StubFunc(&logEvalResult).Reset()

	t.Run("test happy code path", func(t *testing.T) {
		defer gostub.StubFunc(&GetEvalCache, GenFixtureEvalCache()).Reset()
		results := EvalFlagsByTags(models.EvalContext{
			EnableDebug:   true,
			EntityContext: map[string]any{"dl_state": "CA"},
			FlagTags:      []string{"tag1", "tag2"},
		})
		assert.NotZero(t, len(results))
		assert.NotZero(t, results[0].VariantID)
		assert.NotEmpty(t, results[0].FlagTags)
		assert.Len(t, results[0].FlagTags, 2)
		assert.Contains(t, results[0].FlagTags, "tag1")
		assert.Contains(t, results[0].FlagTags, "tag2")
	})

	t.Run("test happy code path with ALL operator", func(t *testing.T) {
		defer gostub.StubFunc(&GetEvalCache, GenFixtureEvalCache()).Reset()
		op := models.EvaluationBatchRequestFlagTagsOperatorALL
		results := EvalFlagsByTags(models.EvalContext{
			EnableDebug:      true,
			EntityContext:    map[string]any{"dl_state": "CA"},
			FlagTags:         []string{"tag1", "tag2"},
			FlagTagsOperator: &op,
		})
		assert.NotZero(t, len(results))
		assert.NotZero(t, results[0].VariantID)
		assert.NotEmpty(t, results[0].FlagTags)
		assert.Len(t, results[0].FlagTags, 2)
		assert.Contains(t, results[0].FlagTags, "tag1")
		assert.Contains(t, results[0].FlagTags, "tag2")
	})

	t.Run("test happy code path with ANY operator", func(t *testing.T) {
		defer gostub.StubFunc(&GetEvalCache, GenFixtureEvalCache()).Reset()
		op := models.EvaluationBatchRequestFlagTagsOperatorANY
		results := EvalFlagsByTags(models.EvalContext{
			EnableDebug:      true,
			EntityContext:    map[string]any{"dl_state": "CA"},
			FlagTags:         []string{"tag1"},
			FlagTagsOperator: &op,
		})
		assert.NotZero(t, len(results))
		assert.NotZero(t, results[0].VariantID)
		assert.NotEmpty(t, results[0].FlagTags)
		assert.Len(t, results[0].FlagTags, 2)
		assert.Contains(t, results[0].FlagTags, "tag1")
		assert.Contains(t, results[0].FlagTags, "tag2")
	})

	t.Run("test mixed match with ALL operator", func(t *testing.T) {
		defer gostub.StubFunc(&GetEvalCache, GenFixtureEvalCache()).Reset()
		op := models.EvaluationBatchRequestFlagTagsOperatorALL
		results := EvalFlagsByTags(models.EvalContext{
			EnableDebug:      true,
			EntityContext:    map[string]any{"dl_state": "CA"},
			FlagTags:         []string{"tag1", "tag_not_exist"},
			FlagTagsOperator: &op,
		})
		assert.Zero(t, len(results))
	})

	t.Run("test mixed match with ANY operator", func(t *testing.T) {
		defer gostub.StubFunc(&GetEvalCache, GenFixtureEvalCache()).Reset()
		op := models.EvaluationBatchRequestFlagTagsOperatorANY
		results := EvalFlagsByTags(models.EvalContext{
			EnableDebug:      true,
			EntityContext:    map[string]any{"dl_state": "CA"},
			FlagTags:         []string{"tag1", "tag_not_exist"},
			FlagTagsOperator: &op,
		})
		assert.NotZero(t, len(results))
		assert.NotZero(t, results[0].VariantID)
		assert.Contains(t, results[0].FlagTags, "tag1")
	})

	t.Run("test no match", func(t *testing.T) {
		defer gostub.StubFunc(&GetEvalCache, GenFixtureEvalCache()).Reset()
		results := EvalFlagsByTags(models.EvalContext{
			EnableDebug:   true,
			EntityContext: map[string]any{"dl_state": "CA"},
			FlagTags:      []string{"tag_not_exist"},
		})
		assert.Zero(t, len(results))
	})

	t.Run("test empty tags", func(t *testing.T) {
		defer gostub.StubFunc(&GetEvalCache, GenFixtureEvalCache()).Reset()
		results := EvalFlagsByTags(models.EvalContext{
			EnableDebug:   true,
			EntityContext: map[string]any{"dl_state": "CA"},
			FlagTags:      []string{},
		})
		assert.Zero(t, len(results))
	})
}

func TestPostEvaluation(t *testing.T) {
	t.Parallel()
	t.Run("test empty body", func(t *testing.T) {
		t.Parallel()
		defer gostub.StubFunc(&EvalFlag, &models.EvalResult{}).Reset()
		e := NewEval()
		resp := e.PostEvaluation(evaluation.PostEvaluationParams{})
		assert.NotNil(t, resp)
	})

	t.Run("test happy code path", func(t *testing.T) {
		t.Parallel()
		defer gostub.StubFunc(&EvalFlag, &models.EvalResult{}).Reset()
		e := NewEval()
		resp := e.PostEvaluation(evaluation.PostEvaluationParams{
			Body: &models.EvalContext{
				EnableDebug:   true,
				EntityContext: map[string]any{"dl_state": "CA", "state": "NY"},
				EntityID:      "entityID1",
				EntityType:    "entityType1",
				FlagID:        int64(100),
			},
		})
		assert.NotNil(t, resp)
	})
}

func TestPostEvaluationBatch(t *testing.T) {
	t.Run("test happy code path", func(t *testing.T) {
		defer gostub.StubFunc(&EvalFlag, &models.EvalResult{}).Reset()
		e := NewEval()
		resp := e.PostEvaluationBatch(evaluation.PostEvaluationBatchParams{
			Body: &models.EvaluationBatchRequest{
				EnableDebug: true,
				Entities: []*models.EvaluationEntity{
					{
						EntityContext: map[string]any{"dl_state": "CA", "state": "NY"},
						EntityID:      "entityID1",
						EntityType:    "entityType1",
					},
				},
				FlagIDs:  []int64{100, 200},
				FlagKeys: []string{"flag_key_1", "flag_key_2"},
			},
		})
		assert.NotNil(t, resp)
	})

	t.Run("test duplicate flagKeys are deduplicated", func(t *testing.T) {
		evalCount := 0
		originalEvalFlag := EvalFlag
		EvalFlag = func(_ models.EvalContext) *models.EvalResult {
			evalCount++
			return &models.EvalResult{}
		}
		defer func() { EvalFlag = originalEvalFlag }()

		e := NewEval()
		// Send 100 duplicate flagKeys - should only evaluate once
		flagKeys := make([]string, 100)
		for i := range flagKeys {
			flagKeys[i] = "same_flag_key"
		}
		resp := e.PostEvaluationBatch(evaluation.PostEvaluationBatchParams{
			Body: &models.EvaluationBatchRequest{
				EnableDebug: true,
				Entities: []*models.EvaluationEntity{
					{
						EntityContext: map[string]any{"dl_state": "CA"},
						EntityID:      "entityID1",
						EntityType:    "entityType1",
					},
				},
				FlagKeys: flagKeys,
			},
		})
		_, ok := resp.(*evaluation.PostEvaluationBatchOK)
		assert.True(t, ok, "expected PostEvaluationBatchOK response")
		assert.Equal(t, 1, evalCount, "expected only 1 evaluation after deduplication")
	})

	t.Run("test duplicate flagIDs are deduplicated", func(t *testing.T) {
		evalCount := 0
		originalEvalFlag := EvalFlag
		EvalFlag = func(_ models.EvalContext) *models.EvalResult {
			evalCount++
			return &models.EvalResult{}
		}
		defer func() { EvalFlag = originalEvalFlag }()

		e := NewEval()
		// Send 100 duplicate flagIDs - should only evaluate once
		flagIDs := make([]int64, 100)
		for i := range flagIDs {
			flagIDs[i] = 123
		}
		resp := e.PostEvaluationBatch(evaluation.PostEvaluationBatchParams{
			Body: &models.EvaluationBatchRequest{
				EnableDebug: true,
				Entities: []*models.EvaluationEntity{
					{
						EntityContext: map[string]any{"dl_state": "CA"},
						EntityID:      "entityID1",
						EntityType:    "entityType1",
					},
				},
				FlagIDs: flagIDs,
			},
		})
		_, ok := resp.(*evaluation.PostEvaluationBatchOK)
		assert.True(t, ok, "expected PostEvaluationBatchOK response")
		assert.Equal(t, 1, evalCount, "expected only 1 evaluation after deduplication")
	})

	t.Run("test mixed duplicates are deduplicated", func(t *testing.T) {
		evalCount := 0
		originalEvalFlag := EvalFlag
		EvalFlag = func(_ models.EvalContext) *models.EvalResult {
			evalCount++
			return &models.EvalResult{}
		}
		defer func() { EvalFlag = originalEvalFlag }()

		e := NewEval()
		// 50 duplicates of key_1, 50 duplicates of key_2 = 2 unique keys
		flagKeys := make([]string, 100)
		for i := range flagKeys {
			if i%2 == 0 {
				flagKeys[i] = "flag_key_1"
			} else {
				flagKeys[i] = "flag_key_2"
			}
		}
		resp := e.PostEvaluationBatch(evaluation.PostEvaluationBatchParams{
			Body: &models.EvaluationBatchRequest{
				EnableDebug: true,
				Entities: []*models.EvaluationEntity{
					{
						EntityContext: map[string]any{"dl_state": "CA"},
						EntityID:      "entityID1",
						EntityType:    "entityType1",
					},
				},
				FlagKeys: flagKeys,
			},
		})
		_, ok := resp.(*evaluation.PostEvaluationBatchOK)
		assert.True(t, ok, "expected PostEvaluationBatchOK response")
		assert.Equal(t, 2, evalCount, "expected 2 evaluations after deduplication")
	})

	t.Run("test batch size limit exceeded", func(t *testing.T) {
		originalBatchSize := config.Config.EvalBatchSize
		config.Config.EvalBatchSize = 10 // Set max batch size to 10
		defer func() { config.Config.EvalBatchSize = originalBatchSize }()

		e := NewEval()
		// 10 entities * 2 flagIDs = 20 evaluations (exceeds limit of 10)
		entities := make([]*models.EvaluationEntity, 10)
		for i := range entities {
			entities[i] = &models.EvaluationEntity{
				EntityContext: map[string]any{"dl_state": "CA"},
				EntityID:      fmt.Sprintf("entity%d", i),
				EntityType:    "entityType1",
			}
		}
		resp := e.PostEvaluationBatch(evaluation.PostEvaluationBatchParams{
			Body: &models.EvaluationBatchRequest{
				EnableDebug: true,
				Entities:    entities,
				FlagIDs:     []int64{100, 200},
			},
		})
		_, ok := resp.(*evaluation.PostEvaluationBatchDefault)
		assert.True(t, ok, "expected PostEvaluationBatchDefault response for size exceeded")
	})

	t.Run("test batch size limit not exceeded", func(t *testing.T) {
		originalBatchSize := config.Config.EvalBatchSize
		config.Config.EvalBatchSize = 100 // Set max batch size to 100
		defer func() { config.Config.EvalBatchSize = originalBatchSize }()

		defer gostub.StubFunc(&EvalFlag, &models.EvalResult{}).Reset()

		e := NewEval()
		// 10 entities * 2 flagIDs = 20 evaluations (within limit of 100)
		entities := make([]*models.EvaluationEntity, 10)
		for i := range entities {
			entities[i] = &models.EvaluationEntity{
				EntityContext: map[string]any{"dl_state": "CA"},
				EntityID:      fmt.Sprintf("entity%d", i),
				EntityType:    "entityType1",
			}
		}
		resp := e.PostEvaluationBatch(evaluation.PostEvaluationBatchParams{
			Body: &models.EvaluationBatchRequest{
				EnableDebug: true,
				Entities:    entities,
				FlagIDs:     []int64{100, 200},
			},
		})
		_, ok := resp.(*evaluation.PostEvaluationBatchOK)
		assert.True(t, ok, "expected PostEvaluationBatchOK response when within limit")
	})

	t.Run("test batch size limit disabled when zero", func(t *testing.T) {
		originalBatchSize := config.Config.EvalBatchSize
		config.Config.EvalBatchSize = 0 // Disable batch size limit
		defer func() { config.Config.EvalBatchSize = originalBatchSize }()

		defer gostub.StubFunc(&EvalFlag, &models.EvalResult{}).Reset()

		e := NewEval()
		// Large batch that would normally exceed limit
		entities := make([]*models.EvaluationEntity, 1000)
		for i := range entities {
			entities[i] = &models.EvaluationEntity{
				EntityContext: map[string]any{"dl_state": "CA"},
				EntityID:      fmt.Sprintf("entity%d", i),
				EntityType:    "entityType1",
			}
		}
		resp := e.PostEvaluationBatch(evaluation.PostEvaluationBatchParams{
			Body: &models.EvaluationBatchRequest{
				EnableDebug: true,
				Entities:    entities,
				FlagIDs:     []int64{100, 200},
			},
		})
		_, ok := resp.(*evaluation.PostEvaluationBatchOK)
		assert.True(t, ok, "expected PostEvaluationBatchOK response when limit is disabled")
	})
}

func TestTagsPostEvaluationBatch(t *testing.T) {
	t.Parallel()
	t.Run("test happy code path", func(t *testing.T) {
		t.Parallel()
		defer gostub.StubFunc(&EvalFlag, &models.EvalResult{}).Reset()
		e := NewEval()
		resp := e.PostEvaluationBatch(evaluation.PostEvaluationBatchParams{
			Body: &models.EvaluationBatchRequest{
				EnableDebug: true,
				FlagTags:    []string{"tag1", "tag2"},
				Entities: []*models.EvaluationEntity{
					{
						EntityContext: map[string]any{"dl_state": "CA", "state": "NY"},
						EntityID:      "entityID1",
						EntityType:    "entityType1",
					},
				},
			},
		})
		assert.NotNil(t, resp)
	})
}

func TestRateLimitPerFlagConsoleLogging(t *testing.T) {
	t.Parallel()
	r := &models.EvalResult{FlagID: 1}
	t.Run("running fast triggers rate limiting", func(t *testing.T) {
		t.Parallel()
		for range 100 {
			rateLimitPerFlagConsoleLogging(r)
		}
	})
}

func BenchmarkEvalFlag(b *testing.B) {
	b.StopTimer()
	defer gostub.StubFunc(&logEvalResult).Reset()
	defer gostub.StubFunc(&GetEvalCache, GenFixtureEvalCache()).Reset()
	b.StartTimer()
	for i := 0; i < b.N; i++ {
		EvalFlag(models.EvalContext{
			EntityContext: map[string]any{"dl_state": "CA"},
			EntityID:      "entityID1",
			EntityType:    "entityType1",
			FlagID:        int64(100),
		})
	}
}

func BenchmarkEvalFlagsByTags(b *testing.B) {
	b.StopTimer()
	defer gostub.StubFunc(&logEvalResult).Reset()
	defer gostub.StubFunc(&GetEvalCache, GenFixtureEvalCache()).Reset()
	b.StartTimer()
	for i := 0; i < b.N; i++ {
		EvalFlagsByTags(models.EvalContext{
			EntityContext: map[string]any{"dl_state": "CA"},
			EntityID:      "entityID1",
			EntityType:    "entityType1",
			FlagTags:      []string{"tag1", "tag2"},
		})
	}
}

func genBenchmarkEvalCache(numFlags int) (*EvalCache, []int64, []string) {
	idCache := make(map[string]*entity.Flag, numFlags)
	keyCache := make(map[string]*entity.Flag, numFlags)
	tagCache := make(map[string]map[uint]*entity.Flag)
	flagIDs := make([]int64, 0, numFlags)
	flagKeys := make([]string, 0, numFlags)

	for i := range numFlags {
		f := entity.GenFixtureFlag()
		f.ID = uint(100 + i)
		f.Key = fmt.Sprintf("flag_key_%d", 100+i)
		f.Tags = []entity.Tag{
			{Value: "tag1"},
			{Value: "tag2"},
			{Value: fmt.Sprintf("cohort_%d", i%3)},
		}

		for vi := range f.Variants {
			f.Variants[vi].ID = uint(300 + i*10 + vi)
			f.Variants[vi].FlagID = f.ID
		}
		for si := range f.Segments {
			f.Segments[si].FlagID = f.ID
			for di := range f.Segments[si].Distributions {
				if di < len(f.Variants) {
					f.Segments[si].Distributions[di].VariantID = f.Variants[di].ID
					f.Segments[si].Distributions[di].VariantKey = f.Variants[di].Key
				}
			}
		}
		if err := f.PrepareEvaluation(); err != nil {
			panic(err)
		}

		idCache[util.SafeString(f.ID)] = &f
		keyCache[f.Key] = &f
		for _, tag := range f.Tags {
			if _, ok := tagCache[tag.Value]; !ok {
				tagCache[tag.Value] = map[uint]*entity.Flag{}
			}
			tagCache[tag.Value][f.ID] = &f
		}

		flagIDs = append(flagIDs, int64(f.ID))
		flagKeys = append(flagKeys, f.Key)
	}

	return &EvalCache{
		cache: &cacheContainer{
			idCache:  idCache,
			keyCache: keyCache,
			tagCache: tagCache,
		},
	}, flagIDs, flagKeys
}

func BenchmarkPostEvaluationBatch(b *testing.B) {
	b.StopTimer()
	defer gostub.StubFunc(&logEvalResult).Reset()
	evalCache, flagIDs, flagKeys := genBenchmarkEvalCache(10)
	defer gostub.StubFunc(&GetEvalCache, evalCache).Reset()

	numEntities := 10
	entities := make([]*models.EvaluationEntity, numEntities)
	for i := range entities {
		entities[i] = &models.EvaluationEntity{
			EntityContext: map[string]any{"dl_state": "CA", "state": "NY"},
			EntityID:      fmt.Sprintf("entityID%d", i),
			EntityType:    "entityType1",
		}
	}

	e := NewEval()

	b.StartTimer()
	for i := 0; i < b.N; i++ {
		e.PostEvaluationBatch(evaluation.PostEvaluationBatchParams{
			Body: &models.EvaluationBatchRequest{
				EnableDebug: false,
				Entities:    entities,
				FlagIDs:     flagIDs,
				FlagKeys:    flagKeys,
			},
		})
	}
}

// genBenchmarkEvalCacheWithConstraints creates a flag with multiple constraints for targeted benchmarks.
func genBenchmarkEvalCacheWithConstraints(constraints []entity.Constraint) *EvalCache {
	const numFlags = 1
	idCache := make(map[string]*entity.Flag, numFlags)
	keyCache := make(map[string]*entity.Flag, numFlags)

	for i := range numFlags {
		f := entity.GenFixtureFlag()
		f.ID = uint(200 + i)
		f.Key = fmt.Sprintf("flag_key_constraint_%d", 200+i)

		s := entity.GenFixtureSegment()
		s.ID = uint(300 + i)
		s.FlagID = f.ID
		s.Constraints = constraints

		for ci := range s.Constraints {
			s.Constraints[ci].SegmentID = s.ID
		}

		// Reset distributions to match variants
		for di := range s.Distributions {
			if di < len(f.Variants) {
				s.Distributions[di].VariantID = f.Variants[di].ID
				s.Distributions[di].VariantKey = f.Variants[di].Key
			}
		}

		s.PrepareEvaluation()
		f.Segments = []entity.Segment{s}
		f.PrepareEvaluation()

		idCache[util.SafeString(f.ID)] = &f
		keyCache[f.Key] = &f
	}

	return &EvalCache{
		cache: &cacheContainer{
			idCache:  idCache,
			keyCache: keyCache,
			tagCache: make(map[string]map[uint]*entity.Flag),
		},
	}
}

// genBenchmarkEvalCacheWithSegments creates a flag with multiple segments for targeted benchmarks.
func genBenchmarkEvalCacheWithSegments(numSegments int) *EvalCache {
	idCache := make(map[string]*entity.Flag, 1)
	keyCache := make(map[string]*entity.Flag, 1)

	f := entity.GenFixtureFlag()
	f.ID = uint(300)
	f.Key = "flag_key_multi_segment"

	segments := make([]entity.Segment, numSegments)
	for si := range numSegments {
		s := entity.GenFixtureSegment()
		s.ID = uint(400 + si)
		s.FlagID = f.ID
		s.Rank = uint(si)

		// For segments before the last one, use a non-matching constraint
		if si < numSegments-1 {
			s.Constraints = []entity.Constraint{
				{
					Model:     gorm.Model{ID: uint(500 + si)},
					SegmentID: s.ID,
					Property:  "dl_state",
					Operator:  models.ConstraintOperatorEQ,
					Value:     `"NONEXISTENT"`,
				},
			}
		}
		// Last segment matches

		for di := range s.Distributions {
			if di < len(f.Variants) {
				s.Distributions[di].VariantID = f.Variants[di].ID
				s.Distributions[di].VariantKey = f.Variants[di].Key
			}
		}

		s.PrepareEvaluation()
		segments[si] = s
	}

	f.Segments = segments
	f.PrepareEvaluation()

	idCache[util.SafeString(f.ID)] = &f
	keyCache[f.Key] = &f

	return &EvalCache{
		cache: &cacheContainer{
			idCache:  idCache,
			keyCache: keyCache,
			tagCache: make(map[string]map[uint]*entity.Flag),
		},
	}
}

// BenchmarkEvalFlag_ShortCircuit benchmarks evaluation where the first of 5 constraints
// fails (false AND ...), which triggers short-circuit evaluation in v0.2.4.
func BenchmarkEvalFlag_ShortCircuit(b *testing.B) {
	b.StopTimer()
	defer gostub.StubFunc(&logEvalResult).Reset()

	constraints := []entity.Constraint{
		{Model: gorm.Model{ID: 600}, SegmentID: 301, Property: "dl_state", Operator: models.ConstraintOperatorEQ, Value: `"NONEXISTENT"`},
		{Model: gorm.Model{ID: 601}, SegmentID: 301, Property: "state", Operator: models.ConstraintOperatorEQ, Value: `"CA"`},
		{Model: gorm.Model{ID: 602}, SegmentID: 301, Property: "region", Operator: models.ConstraintOperatorEQ, Value: `"west"`},
		{Model: gorm.Model{ID: 603}, SegmentID: 301, Property: "country", Operator: models.ConstraintOperatorEQ, Value: `"US"`},
		{Model: gorm.Model{ID: 604}, SegmentID: 301, Property: "active", Operator: models.ConstraintOperatorEQ, Value: `"true"`},
	}
	evalCache := genBenchmarkEvalCacheWithConstraints(constraints)
	defer gostub.StubFunc(&GetEvalCache, evalCache).Reset()

	b.StartTimer()
	for i := 0; i < b.N; i++ {
		EvalFlag(models.EvalContext{
			EntityContext: map[string]any{"dl_state": "CA", "state": "NY"},
			EntityID:      "entityID1",
			EntityType:    "entityType1",
			FlagID:        int64(200),
		})
	}
}

// BenchmarkEvalFlag_AllMatch benchmarks evaluation where 5 constraints ALL match.
// Tests var resolution performance with no short-circuit benefit.
func BenchmarkEvalFlag_AllMatch(b *testing.B) {
	b.StopTimer()
	defer gostub.StubFunc(&logEvalResult).Reset()

	constraints := []entity.Constraint{
		{Model: gorm.Model{ID: 700}, SegmentID: 302, Property: "dl_state", Operator: models.ConstraintOperatorEQ, Value: `"CA"`},
		{Model: gorm.Model{ID: 701}, SegmentID: 302, Property: "state", Operator: models.ConstraintOperatorEQ, Value: `"CA"`},
		{Model: gorm.Model{ID: 702}, SegmentID: 302, Property: "region", Operator: models.ConstraintOperatorEQ, Value: `"west"`},
		{Model: gorm.Model{ID: 703}, SegmentID: 302, Property: "country", Operator: models.ConstraintOperatorEQ, Value: `"US"`},
		{Model: gorm.Model{ID: 704}, SegmentID: 302, Property: "active", Operator: models.ConstraintOperatorEQ, Value: `"true"`},
	}
	evalCache := genBenchmarkEvalCacheWithConstraints(constraints)
	defer gostub.StubFunc(&GetEvalCache, evalCache).Reset()

	b.StartTimer()
	for i := 0; i < b.N; i++ {
		EvalFlag(models.EvalContext{
			EntityContext: map[string]any{
				"dl_state": "CA",
				"state":    "CA",
				"region":   "west",
				"country":  "US",
				"active":   "true",
			},
			EntityID:   "entityID1",
			EntityType: "entityType1",
			FlagID:     int64(202),
		})
	}
}

// BenchmarkEvalFlag_Regex benchmarks evaluation with regex operators (EREG).
// Highlights regex caching improvement in v0.2.4.
func BenchmarkEvalFlag_Regex(b *testing.B) {
	b.StopTimer()
	defer gostub.StubFunc(&logEvalResult).Reset()

	constraints := []entity.Constraint{
		{Model: gorm.Model{ID: 800}, SegmentID: 303, Property: "status", Operator: models.ConstraintOperatorEREG, Value: `"/^5[0-9][0-9]$/"`},
	}
	evalCache := genBenchmarkEvalCacheWithConstraints(constraints)
	defer gostub.StubFunc(&GetEvalCache, evalCache).Reset()

	b.StartTimer()
	for i := 0; i < b.N; i++ {
		EvalFlag(models.EvalContext{
			EntityContext: map[string]any{"status": "503"},
			EntityID:      "entityID1",
			EntityType:    "entityType1",
			FlagID:        int64(203),
		})
	}
}

// BenchmarkEvalFlag_Complex benchmarks evaluation with a mix of operators
// (AND, OR, IN, CONTAINS) to test overall expression evaluation performance.
func BenchmarkEvalFlag_Complex(b *testing.B) {
	b.StopTimer()
	defer gostub.StubFunc(&logEvalResult).Reset()

	constraints := []entity.Constraint{
		{Model: gorm.Model{ID: 900}, SegmentID: 304, Property: "dl_state", Operator: models.ConstraintOperatorEQ, Value: `"CA"`},
		{Model: gorm.Model{ID: 901}, SegmentID: 304, Property: "tier", Operator: models.ConstraintOperatorIN, Value: `["premium", "enterprise"]`},
		{Model: gorm.Model{ID: 902}, SegmentID: 304, Property: "age", Operator: models.ConstraintOperatorGT, Value: "18"},
		{Model: gorm.Model{ID: 903}, SegmentID: 304, Property: "email", Operator: models.ConstraintOperatorCONTAINS, Value: `"@company.com"`},
		{Model: gorm.Model{ID: 904}, SegmentID: 304, Property: "status", Operator: models.ConstraintOperatorNEQ, Value: `"banned"`},
	}
	evalCache := genBenchmarkEvalCacheWithConstraints(constraints)
	defer gostub.StubFunc(&GetEvalCache, evalCache).Reset()

	b.StartTimer()
	for i := 0; i < b.N; i++ {
		EvalFlag(models.EvalContext{
			EntityContext: map[string]any{
				"dl_state": "CA",
				"tier":     "premium",
				"age":      25,
				"email":    "user@company.com",
				"status":   "active",
			},
			EntityID:   "entityID1",
			EntityType: "entityType1",
			FlagID:     int64(204),
		})
	}
}

// BenchmarkEvalFlag_ManySegments benchmarks evaluation with 10 segments where
// only the last segment's constraints match. Tests segment iteration performance.
func BenchmarkEvalFlag_ManySegments(b *testing.B) {
	b.StopTimer()
	defer gostub.StubFunc(&logEvalResult).Reset()

	evalCache := genBenchmarkEvalCacheWithSegments(10)
	defer gostub.StubFunc(&GetEvalCache, evalCache).Reset()

	b.StartTimer()
	for i := 0; i < b.N; i++ {
		EvalFlag(models.EvalContext{
			EntityContext: map[string]any{"dl_state": "CA"},
			EntityID:      "entityID1",
			EntityType:    "entityType1",
			FlagID:        int64(300),
		})
	}
}

func BenchmarkPostEvaluationBatchWithTags(b *testing.B) {
	b.StopTimer()
	defer gostub.StubFunc(&logEvalResult).Reset()
	evalCache, _, _ := genBenchmarkEvalCache(10)
	defer gostub.StubFunc(&GetEvalCache, evalCache).Reset()

	numEntities := 10

	entities := make([]*models.EvaluationEntity, numEntities)
	for i := range entities {
		entities[i] = &models.EvaluationEntity{
			EntityContext: map[string]any{"dl_state": "CA", "state": "NY"},
			EntityID:      fmt.Sprintf("entityID%d", i),
			EntityType:    "entityType1",
		}
	}

	e := NewEval()
	op := models.EvaluationBatchRequestFlagTagsOperatorALL

	b.StartTimer()
	for i := 0; i < b.N; i++ {
		e.PostEvaluationBatch(evaluation.PostEvaluationBatchParams{
			Body: &models.EvaluationBatchRequest{
				EnableDebug:      false,
				Entities:         entities,
				FlagTags:         []string{"tag1", "tag2"},
				FlagTagsOperator: &op,
			},
		})
	}
}
