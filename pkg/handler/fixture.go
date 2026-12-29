package handler

import (
	"github.com/openflagr/flagr/pkg/entity"
)

// GenFixtureEvalCache generates a fixture
func GenFixtureEvalCache() *EvalCache {
	f := entity.GenFixtureFlag()
	return GenFixtureEvalCacheWithFlags([]entity.Flag{f})
}

// GenFixtureFlagWithTags generates a flag with specific attributes
func GenFixtureFlagWithTags(id uint, key string, enabled bool, tags []string) entity.Flag {
	f := entity.Flag{
		Key:     key,
		Enabled: enabled,
		Tags:    []entity.Tag{},
	}
	f.ID = id
	for _, tag := range tags {
		f.Tags = append(f.Tags, entity.Tag{Value: tag})
	}
	return f
}

// GenFixtureEvalCacheWithFlags generates an EvalCache with multiple flags
func GenFixtureEvalCacheWithFlags(flags []entity.Flag) *EvalCache {
	return newEvalCacheWithContainer(buildCacheContainer(flags))
}
