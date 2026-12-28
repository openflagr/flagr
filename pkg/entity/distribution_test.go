package entity

import (
	"fmt"
	"hash/crc32"
	"math"
	"math/rand"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCRC32(t *testing.T) {
	num1 := crc32Num("entity1", "salt1")
	num2 := crc32Num("entity2", "salt1")
	num3 := crc32Num("entity1", "salt1")
	assert.Equal(t, num1, num3)
	assert.NotEqual(t, num1, num2)
}

func TestBucketByNum(t *testing.T) {
	t.Run("normal cases", func(t *testing.T) {
		d := DistributionArray{
			VariantIDs:          []uint{1111, 2222, 3333},
			PercentsAccumulated: []int{340, 340 + 330, 340 + 330 + 330},
		}

		var vID uint
		var index int

		vID, index = d.bucketByNum(0)
		assert.Equal(t, vID, uint(1111))
		assert.Equal(t, index, 0)

		vID, index = d.bucketByNum(1)
		assert.Equal(t, vID, uint(1111))
		assert.Equal(t, index, 0)

		vID, index = d.bucketByNum(339)
		assert.Equal(t, vID, uint(1111))
		assert.Equal(t, index, 0)

		vID, index = d.bucketByNum(340)
		assert.Equal(t, vID, uint(2222))
		assert.Equal(t, index, 1)

		vID, index = d.bucketByNum(340 + 330 - 1)
		assert.Equal(t, vID, uint(2222))
		assert.Equal(t, index, 1)

		vID, index = d.bucketByNum(340 + 330)
		assert.Equal(t, vID, uint(3333))
		assert.Equal(t, index, 2)

		vID, index = d.bucketByNum(999)
		assert.Equal(t, vID, uint(3333))
		assert.Equal(t, index, 2)
	})

	t.Run("0/1000 cases", func(t *testing.T) {
		d := DistributionArray{
			VariantIDs:          []uint{1111, 2222},
			PercentsAccumulated: []int{0, 1000},
		}
		var vID uint
		var index int

		vID, index = d.bucketByNum(0)
		assert.Equal(t, vID, uint(2222))
		assert.Equal(t, index, 1)

		vID, index = d.bucketByNum(1)
		assert.Equal(t, vID, uint(2222))
		assert.Equal(t, index, 1)

		vID, index = d.bucketByNum(999)
		assert.Equal(t, vID, uint(2222))
		assert.Equal(t, index, 1)
	})

	t.Run("1000/0 cases", func(t *testing.T) {
		d := DistributionArray{
			VariantIDs:          []uint{1111, 2222},
			PercentsAccumulated: []int{1000, 1000},
		}
		var vID uint
		var index int

		vID, index = d.bucketByNum(0)
		assert.Equal(t, vID, uint(1111))
		assert.Equal(t, index, 0)

		vID, index = d.bucketByNum(1)
		assert.Equal(t, vID, uint(1111))
		assert.Equal(t, index, 0)

		vID, index = d.bucketByNum(999)
		assert.Equal(t, vID, uint(1111))
		assert.Equal(t, index, 0)
	})

	t.Run("single variant case", func(t *testing.T) {
		d := DistributionArray{
			VariantIDs:          []uint{1111},
			PercentsAccumulated: []int{1000},
		}
		var vID uint
		var index int

		vID, index = d.bucketByNum(0)
		assert.Equal(t, vID, uint(1111))
		assert.Equal(t, index, 0)

		vID, index = d.bucketByNum(1)
		assert.Equal(t, vID, uint(1111))
		assert.Equal(t, index, 0)
	})
}

func TestRollout(t *testing.T) {
	d := DistributionArray{
		VariantIDs:          []uint{1111, 2222},
		PercentsAccumulated: []int{500, 1000},
	}
	assert.Equal(t, d.rollout(uint(0), uint(100), 0), true)
	assert.Equal(t, d.rollout(uint(0), uint(50), 0), true)
	assert.Equal(t, d.rollout(uint(0), uint(1), 0), true)
	assert.Equal(t, d.rollout(uint(0), uint(0), 0), false)

	assert.Equal(t, d.rollout(uint(0), uint(50), 0), true)
	assert.Equal(t, d.rollout(uint(249), uint(50), 0), true)
	assert.Equal(t, d.rollout(uint(250), uint(50), 0), false)
	assert.Equal(t, d.rollout(uint(499), uint(50), 0), false)

	assert.Equal(t, d.rollout(uint(500), uint(50), 1), true)
	assert.Equal(t, d.rollout(uint(749), uint(50), 1), true)
	assert.Equal(t, d.rollout(uint(750), uint(50), 1), false)
	assert.Equal(t, d.rollout(uint(999), uint(50), 1), false)

	assert.Equal(t, d.rollout(uint(0), uint(34), 0), true)
	assert.Equal(t, d.rollout(uint(500*0.34-1), uint(34), 0), true)
	assert.Equal(t, d.rollout(uint(500*0.34), uint(34), 0), false)
}

func TestRolloutWithEntity(t *testing.T) {
	t.Run("normal distributions cases", func(t *testing.T) {
		d := DistributionArray{
			VariantIDs:          []uint{1111, 2222},
			PercentsAccumulated: []int{500, 1000},
		}
		var vID *uint
		var msg string

		vID, msg = d.Rollout("", "salt", uint(0), true)
		assert.Nil(t, vID)
		assert.Contains(t, msg, "no")

		vID, msg = d.Rollout("entity123", "salt", uint(0), true)
		assert.Nil(t, vID)
		assert.Contains(t, msg, "no")

		vID, msg = d.Rollout("entity123", "salt", uint(100), true)
		assert.NotNil(t, vID)
		assert.Contains(t, msg, "yes")

		vID, msg = d.Rollout("entity123", "salt", uint(1), true)
		assert.Nil(t, vID)
		assert.Contains(t, msg, "no")
	})

	t.Run("empty distributions cases", func(t *testing.T) {
		d := DistributionArray{
			VariantIDs:          []uint{},
			PercentsAccumulated: []int{},
		}
		var vID *uint
		var msg string

		vID, msg = d.Rollout("entity123", "salt", uint(100), true)
		assert.Nil(t, vID)
		assert.Contains(t, msg, "no")
	})

	t.Run("withDebug false hot path", func(t *testing.T) {
		d := DistributionArray{
			VariantIDs:          []uint{1111, 2222},
			PercentsAccumulated: []int{500, 1000},
		}

		vDebug, msgDebug := d.Rollout("entity123", "salt", uint(100), true)
		vFast, msgFast := d.Rollout("entity123", "salt", uint(100), false)
		if assert.NotNil(t, vDebug) && assert.NotNil(t, vFast) {
			assert.Equal(t, *vDebug, *vFast)
		}
		assert.Contains(t, msgDebug, "yes")
		assert.Empty(t, msgFast)

		vDebug, msgDebug = d.Rollout("entity123", "salt", uint(1), true)
		vFast, msgFast = d.Rollout("entity123", "salt", uint(1), false)
		assert.Nil(t, vDebug)
		assert.Nil(t, vFast)
		assert.Contains(t, msgDebug, "no")
		assert.Empty(t, msgFast)

		// validation errors still return messages when withDebug is false
		_, msg := d.Rollout("", "salt", uint(100), false)
		assert.Contains(t, msg, "empty entityID")
		_, msg = d.Rollout("entity123", "salt", uint(0), false)
		assert.Contains(t, msg, "0% rolloutPercent")
	})
}

func TestHashGoldenBuckets(t *testing.T) {
	const uuid = "123e4567-e89b-42d3-a456-426614174000"
	for _, tc := range []struct {
		salt, entityID          string
		crc32, rollout, variant uint
	}{
		{"1", "user1", 187, 924, 738},
		{"8", uuid, 542, 67, 409},
		{"18", uuid, 621, 483, 302},
		{"100", "1000000", 276, 236, 533},
		{"7", "a:b", 526, 160, 286},
	} {
		variantBucket, rolloutBucket := sha256Buckets(tc.entityID, tc.salt)
		assert.Equal(t, tc.crc32, crc32Num(tc.entityID, tc.salt))
		assert.Equal(t, tc.rollout, rolloutBucket)
		assert.Equal(t, tc.variant, variantBucket)
	}
}

func testSplit(hash string, percentA uint) DistributionArray {
	return DistributionArray{
		Hash:                hash,
		VariantIDs:          []uint{1, 2},
		PercentsAccumulated: []int{int(percentA * PercentMultiplier), int(TotalBucketNum)},
	}
}

func assign(d DistributionArray, entityID, salt string, rolloutPercent uint) uint {
	vID, _ := d.Rollout(entityID, salt, rolloutPercent, false)
	if vID == nil {
		return 0
	}
	return *vID
}

const (
	statEntities = 20000
	statFlags    = 100
	statSeed     = 850
	maxZ         = 6.0
)

func forEachIDFormat(t *testing.T, f func(t *testing.T, ids []string)) {
	for name, format := range map[string]func(r *rand.Rand, i int) string{
		"uuid": func(r *rand.Rand, _ int) string {
			return fmt.Sprintf("%08x-%04x-4%03x-%04x-%012x", r.Uint32(), r.Intn(1<<16), r.Intn(1<<12), 0x8000|r.Intn(1<<14), r.Int63n(1<<48))
		},
		"sequential": func(_ *rand.Rand, i int) string { return strconv.Itoa(statEntities + i) },
		"email":      func(_ *rand.Rand, i int) string { return fmt.Sprintf("user%d@example.com", i) },
	} {
		t.Run(name, func(t *testing.T) {
			r := rand.New(rand.NewSource(statSeed))
			ids := make([]string, statEntities)
			for i := range ids {
				ids[i] = format(r, i)
			}
			f(t, ids)
		})
	}
}

func assertShare(t *testing.T, count, total int, p float64, msg string) {
	t.Helper()
	sd := math.Sqrt(float64(total) * p * (1 - p))
	assert.InDelta(t, float64(total)*p, float64(count), maxZ*sd, msg)
}

func TestSHA256Uniform(t *testing.T) {
	const cells = 100
	forEachIDFormat(t, func(t *testing.T, ids []string) {
		for flagID := range statFlags {
			var rollout, variant [cells]int
			for _, id := range ids {
				v, r := sha256Buckets(id, strconv.Itoa(flagID))
				rollout[r%cells]++
				variant[v%cells]++
			}
			for i := range cells {
				assertShare(t, rollout[i], len(ids), 1.0/cells, "rollout bucket")
				assertShare(t, variant[i], len(ids), 1.0/cells, "variant bucket")
			}
		}
	})
}

func TestSHA256SplitHoldsAtEveryRollout(t *testing.T) {
	const flags = 10
	forEachIDFormat(t, func(t *testing.T, ids []string) {
		for _, percentA := range []uint{1, 5, 50, 99} {
			for _, rollout := range []uint{1, 5, 20, 100} {
				enrolled, inA := 0, 0
				for flagID := range flags {
					for _, id := range ids {
						switch assign(testSplit(FlagHashSHA256, percentA), id, strconv.Itoa(flagID), rollout) {
						case 1:
							enrolled++
							inA++
						case 2:
							enrolled++
						}
					}
				}
				msg := fmt.Sprintf("%d%% variant at %d%% rollout", percentA, rollout)
				assertShare(t, enrolled, flags*len(ids), float64(rollout)/100, msg)
				assertShare(t, inA, enrolled, float64(percentA)/100, msg)
			}
		}
	})
}

func worstPairZ(hash string, ids []string, rolloutPercent uint) float64 {
	sets := make([][]float64, statFlags)
	for f := range sets {
		mean := 0.0
		sets[f] = make([]float64, len(ids))
		for i, id := range ids {
			if assign(testSplit(hash, 50), id, strconv.Itoa(f+1), rolloutPercent) == 1 {
				sets[f][i] = 1
				mean += 1 / float64(len(ids))
			}
		}
		for i := range ids {
			sets[f][i] = (sets[f][i] - mean) / math.Sqrt(mean*(1-mean))
		}
	}
	worst := 0.0
	for a := range sets {
		for b := range a {
			dot := 0.0
			for i := range ids {
				dot += sets[a][i] * sets[b][i]
			}
			worst = max(worst, math.Abs(dot)/math.Sqrt(float64(len(ids))))
		}
	}
	return worst
}

func TestFlagsAreIndependent(t *testing.T) {
	forEachIDFormat(t, func(t *testing.T, ids []string) {
		assert.Less(t, worstPairZ(FlagHashSHA256, ids, 100), maxZ)
		assert.Less(t, worstPairZ(FlagHashSHA256, ids, 10), maxZ)
		assert.Greater(t, worstPairZ(FlagHashCRC32, ids, 100), maxZ, "the check must detect crc32's known correlation")
	})
}

func TestSHA256SplitChangeMovesTheMinimum(t *testing.T) {
	forEachIDFormat(t, func(t *testing.T, ids []string) {
		for _, rollout := range []uint{20, 100} {
			for _, to := range []uint{60, 90, 100} {
				enrolled, moved := 0, 0
				for _, id := range ids {
					before := assign(testSplit(FlagHashSHA256, 50), id, "8", rollout)
					if before != 0 {
						enrolled++
					}
					if assign(testSplit(FlagHashSHA256, to), id, "8", rollout) != before {
						moved++
					}
				}
				assertShare(t, moved, enrolled, float64(to-50)/100, fmt.Sprintf("50%% -> %d%% at %d%% rollout", to, rollout))
			}
		}
	})
}

func FuzzSHA256Stickiness(f *testing.F) {
	f.Add("user1", "1", uint8(20), uint8(50), uint8(50), uint8(60))
	f.Add("用户", "4294967295", uint8(0), uint8(100), uint8(0), uint8(100))
	f.Fuzz(func(t *testing.T, id, salt string, r1, r2, s1, s2 uint8) {
		if id == "" {
			return
		}
		rollout, moreRollout := uint(r1%101), uint(r2%101)
		if rollout > moreRollout {
			rollout, moreRollout = moreRollout, rollout
		}
		percentA, morePercentA := uint(s1%101), uint(s2%101)
		if percentA > morePercentA {
			percentA, morePercentA = morePercentA, percentA
		}
		d := testSplit(FlagHashSHA256, percentA)
		before := assign(d, id, salt, rollout)

		require.Equal(t, before, assign(d, id, salt, rollout), "deterministic")
		require.Zero(t, assign(d, id, salt, 0), "0% enrolls nobody")
		require.NotZero(t, assign(d, id, salt, 100), "100% enrolls everybody")
		if before != 0 {
			require.Equal(t, before, assign(d, id, salt, moreRollout), "raising rollout keeps the variant")
		}
		after := assign(testSplit(FlagHashSHA256, morePercentA), id, salt, rollout)
		require.Equal(t, before == 0, after == 0, "changing the split keeps enrollment")
		if before == 1 {
			require.Equal(t, before, after, "nobody leaves the growing variant")
		}
	})
}

func FuzzCRC32Unchanged(f *testing.F) {
	f.Add("user1", "1", uint8(50), uint8(100))
	f.Add("123e4567-e89b-42d3-a456-426614174000", "8", uint8(99), uint8(1))
	f.Fuzz(func(t *testing.T, id, salt string, split, rollout uint8) {
		percentA, rolloutPercent := uint(split%101), uint(rollout%101)
		num := uint(crc32.ChecksumIEEE([]byte(salt+id))) % 1000
		want, lo, hi := uint(1), uint(0), percentA*10
		if num >= hi {
			want, lo, hi = 2, hi, 1000
		}
		if id == "" || rolloutPercent == 0 || (rolloutPercent < 100 && 100*(num-lo) > (hi-lo-1)*rolloutPercent) {
			want = 0
		}
		require.Equal(t, want, assign(testSplit(FlagHashCRC32, percentA), id, salt, rolloutPercent))
	})
}

func BenchmarkRollout(b *testing.B) {
	for _, hash := range []string{FlagHashCRC32, FlagHashSHA256} {
		d := testSplit(hash, 50)
		b.Run("hash="+hash, func(b *testing.B) {
			for b.Loop() {
				d.Rollout("123e4567-e89b-42d3-a456-426614174000", "118", 100, false)
			}
		})
	}
}
