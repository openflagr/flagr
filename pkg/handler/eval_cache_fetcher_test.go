package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/openflagr/flagr/pkg/config"
	"github.com/openflagr/flagr/pkg/entity"
	"github.com/stretchr/testify/assert"
)

func TestJSONFileFetcher(t *testing.T) {
	t.Parallel()
	t.Run("happy code path", func(t *testing.T) {
		t.Parallel()
		jff := &jsonFileFetcher{filePath: "./testdata/sample_eval_cache.json"}
		fs, err := jff.fetch()
		assert.NoError(t, err)
		assert.NotZero(t, len(fs))
	})

	t.Run("non-exists file path", func(t *testing.T) {
		t.Parallel()
		jff := &jsonFileFetcher{filePath: "./testdata/non-exists.json"}
		fs, err := jff.fetch()
		assert.Error(t, err)
		assert.Zero(t, fs)
	})
}

func TestJSONHTTPFetcher(t *testing.T) {
	t.Parallel()
	t.Run("happy code path", func(t *testing.T) {
		t.Parallel()
		h := func(w http.ResponseWriter, r *http.Request) {
			b, _ := os.ReadFile("./testdata/sample_eval_cache.json")
			w.Write(b)
		}

		server := httptest.NewServer(http.HandlerFunc(h))
		defer server.Close()

		jhf := &jsonHTTPFetcher{url: server.URL}
		fs, err := jhf.fetch()
		assert.NoError(t, err)
		assert.NotZero(t, len(fs))
	})

	t.Run("non-exists file path", func(t *testing.T) {
		t.Parallel()
		jhf := &jsonHTTPFetcher{url: "http://invalid-url"}
		fs, err := jhf.fetch()
		assert.Error(t, err)
		assert.Zero(t, len(fs))
	})
}

func TestUnmarshalFlagsHash(t *testing.T) {
	t.Parallel()
	for field, want := range map[string]string{
		``:                   "",
		`, "Hash": null`:     "",
		`, "Hash": ""`:       "",
		`, "Hash": "crc32"`:  entity.FlagHashCRC32,
		`, "Hash": "sha256"`: entity.FlagHashSHA256,
	} {
		flags, err := unmarshalFlags([]byte(`{"Flags": [{"Key": "k"` + field + `}]}`))
		assert.NoError(t, err)
		exported, err := json.Marshal(EvalCacheJSON{Flags: flags})
		assert.NoError(t, err)
		flags, err = unmarshalFlags(exported)
		assert.NoError(t, err)
		assert.Equal(t, want, flags[0].Hash, field)
	}

	r := ValidateFlags([]entity.Flag{{Key: "k", Hash: "sha-256"}})
	assert.Equal(t, []string{`flag "k": unknown hash "sha-256"`}, r.Errors)
}

func setDBDriverConfig(driver string, evalOnlyMode bool) (reset func()) {
	old := config.Config
	config.Config.DBDriver = driver
	config.Config.EvalOnlyMode = evalOnlyMode

	return func() {
		config.Config = old
	}
}

func TestNewFetcher(t *testing.T) {
	t.Run("regular db", func(t *testing.T) {
		reset := setDBDriverConfig("sqlite3", false)
		defer reset()

		fetcher, err := newFetcher()
		assert.NoError(t, err)
		assert.NotNil(t, fetcher)
	})

	t.Run("json file", func(t *testing.T) {
		reset := setDBDriverConfig("json_file", true)
		defer reset()

		fetcher, err := newFetcher()
		assert.NoError(t, err)
		assert.NotNil(t, fetcher)
	})

	t.Run("json http", func(t *testing.T) {
		reset := setDBDriverConfig("json_http", true)
		defer reset()

		fetcher, err := newFetcher()
		assert.NoError(t, err)
		assert.NotNil(t, fetcher)
	})

	t.Run("invalid driver", func(t *testing.T) {
		reset := setDBDriverConfig("invalid_driver", true)
		defer reset()

		fetcher, err := newFetcher()
		assert.Error(t, err)
		assert.Nil(t, fetcher)
	})
}
