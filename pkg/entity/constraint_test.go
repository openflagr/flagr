package entity

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/openflagr/flagr/swagger_gen/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zhouzhuojie/conditions"
)

func TestConstraintToExpr(t *testing.T) {
	t.Parallel()
	t.Run("empty case", func(t *testing.T) {
		c := Constraint{}
		expr, err := c.ToExpr()
		assert.Error(t, err)
		assert.Nil(t, expr)
	})

	t.Run("not supported operator case", func(t *testing.T) {
		c := Constraint{
			SegmentID: 0,
			Property:  "dl_state",
			Operator:  "===",
			Value:     "\"CA\"",
		}
		expr, err := c.ToExpr()
		assert.Error(t, err)
		assert.Nil(t, expr)
	})

	t.Run("parse error - invalid ]", func(t *testing.T) {
		c := Constraint{
			SegmentID: 0,
			Property:  "dl_state",
			Operator:  models.ConstraintOperatorEQ,
			Value:     "\"CA\"]", // Invalid "]"
		}
		expr, err := c.ToExpr()
		assert.Error(t, err)
		assert.Nil(t, expr)
	})

	t.Run("parse error - no quotes", func(t *testing.T) {
		c := Constraint{
			SegmentID: 0,
			Property:  "dl_state",
			Operator:  models.ConstraintOperatorEQ,
			Value:     "NY", // Invalid string b/c no ""
		}
		expr, err := c.ToExpr()
		assert.Error(t, err)
		assert.Nil(t, expr)
	})

	t.Run("parse error - no quotes in array", func(t *testing.T) {
		c := Constraint{
			SegmentID: 0,
			Property:  "dl_state",
			Operator:  models.ConstraintOperatorIN,
			Value:     "[NY]", // Invalid string b/c no ""
		}
		expr, err := c.ToExpr()
		assert.Error(t, err)
		assert.Nil(t, expr)
	})

	t.Run("happy code path - single EQ", func(t *testing.T) {
		c := Constraint{
			SegmentID: 0,
			Property:  "dl_state",
			Operator:  models.ConstraintOperatorEQ,
			Value:     "\"CA\"",
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)
		assert.NotNil(t, expr)
	})

	t.Run("happy code path - IN", func(t *testing.T) {
		c := Constraint{
			SegmentID: 0,
			Property:  "dl_state",
			Operator:  models.ConstraintOperatorIN,
			Value:     `["CA", "NY"]`,
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)
		assert.NotNil(t, expr)
	})
}

func TestConstraintValidate(t *testing.T) {
	t.Parallel()
	t.Run("empty case", func(t *testing.T) {
		c := Constraint{}
		assert.Error(t, c.Validate())
	})

	t.Run("happy code path", func(t *testing.T) {
		c := Constraint{
			SegmentID: 0,
			Property:  "dl_state",
			Operator:  models.ConstraintOperatorEQ,
			Value:     "\"CA\"",
		}
		assert.NoError(t, c.Validate())
	})
}

func TestConstraintArray(t *testing.T) {
	t.Parallel()
	cs := ConstraintArray{
		{
			SegmentID: 0,
			Property:  "dl_state",
			Operator:  models.ConstraintOperatorIN,
			Value:     `["CA", "NY"]`,
		},
		{
			SegmentID: 0,
			Property:  "state",
			Operator:  models.ConstraintOperatorEQ,
			Value:     `{dl_state}`,
		},
	}
	expr, err := cs.ToExpr()
	assert.NoError(t, err)
	assert.NotNil(t, expr)
}

func TestConstraintToExpr_NestedField(t *testing.T) {
	t.Parallel()
	t.Run("dotted path property - EQ", func(t *testing.T) {
		c := Constraint{
			Property: "user.name",
			Operator: models.ConstraintOperatorEQ,
			Value:    `"Alice"`,
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)
		assert.NotNil(t, expr)

		// Should produce: ({user.name} == "Alice")
		// Evaluated against nested context: {"user": {"name": "Alice"}}
		match, err := conditions.Evaluate(expr, map[string]any{"user": map[string]any{"name": "Alice"}})
		assert.NoError(t, err)
		assert.True(t, match)

		match, err = conditions.Evaluate(expr, map[string]any{"user": map[string]any{"name": "Bob"}})
		assert.NoError(t, err)
		assert.False(t, match)
	})

	t.Run("dotted path property - GT", func(t *testing.T) {
		c := Constraint{
			Property: "user.age",
			Operator: models.ConstraintOperatorGT,
			Value:    "18",
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)
		assert.NotNil(t, expr)

		match, err := conditions.Evaluate(expr, map[string]any{"user": map[string]any{"age": float64(25)}})
		assert.NoError(t, err)
		assert.True(t, match)

		match, err = conditions.Evaluate(expr, map[string]any{"user": map[string]any{"age": float64(15)}})
		assert.NoError(t, err)
		assert.False(t, match)
	})

	t.Run("array index property", func(t *testing.T) {
		c := Constraint{
			Property: "users[0]",
			Operator: models.ConstraintOperatorEQ,
			Value:    `"admin"`,
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)
		assert.NotNil(t, expr)

		match, err := conditions.Evaluate(expr, map[string]any{
			"users": []any{"admin", "viewer"},
		})
		assert.NoError(t, err)
		assert.True(t, match)

		match, err = conditions.Evaluate(expr, map[string]any{
			"users": []any{"viewer", "admin"},
		})
		assert.NoError(t, err)
		assert.False(t, match)
	})

	t.Run("array index with dot chained", func(t *testing.T) {
		c := Constraint{
			Property: "users[0].name",
			Operator: models.ConstraintOperatorEQ,
			Value:    `"Alice"`,
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)
		assert.NotNil(t, expr)

		match, err := conditions.Evaluate(expr, map[string]any{
			"users": []any{
				map[string]any{"name": "Alice"},
				map[string]any{"name": "Bob"},
			},
		})
		assert.NoError(t, err)
		assert.True(t, match)
	})

	t.Run("nested path with IN operator", func(t *testing.T) {
		c := Constraint{
			Property: "user.role",
			Operator: models.ConstraintOperatorIN,
			Value:    `["admin", "moderator"]`,
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)
		assert.NotNil(t, expr)

		match, err := conditions.Evaluate(expr, map[string]any{"user": map[string]any{"role": "admin"}})
		assert.NoError(t, err)
		assert.True(t, match)

		match, err = conditions.Evaluate(expr, map[string]any{"user": map[string]any{"role": "viewer"}})
		assert.NoError(t, err)
		assert.False(t, match)
	})

	t.Run("nested path with CONTAINS", func(t *testing.T) {
		c := Constraint{
			Property: "user.tags",
			Operator: models.ConstraintOperatorCONTAINS,
			Value:    `"urgent"`,
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)
		assert.NotNil(t, expr)

		match, err := conditions.Evaluate(expr, map[string]any{
			"user": map[string]any{"tags": []string{"urgent", "billing"}},
		})
		assert.NoError(t, err)
		assert.True(t, match)

		match, err = conditions.Evaluate(expr, map[string]any{
			"user": map[string]any{"tags": []string{"normal", "billing"}},
		})
		assert.NoError(t, err)
		assert.False(t, match)
	})

	t.Run("nested path with regex (string pattern)", func(t *testing.T) {
		c := Constraint{
			Property: "user.status",
			Operator: models.ConstraintOperatorEREG,
			Value:    `"^5[0-9][0-9]$"`,
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)
		assert.NotNil(t, expr)

		match, err := conditions.Evaluate(expr, map[string]any{
			"user": map[string]any{"status": "500"},
		})
		assert.NoError(t, err)
		assert.True(t, match)

		match, err = conditions.Evaluate(expr, map[string]any{
			"user": map[string]any{"status": "400"},
		})
		assert.NoError(t, err)
		assert.False(t, match)
	})

	t.Run("nested path with regex (literal pattern)", func(t *testing.T) {
		c := Constraint{
			Property: "user.status",
			Operator: models.ConstraintOperatorEREG,
			Value:    `/^5[0-9][0-9]$/`,
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)
		assert.NotNil(t, expr)

		match, err := conditions.Evaluate(expr, map[string]any{
			"user": map[string]any{"status": "500"},
		})
		assert.NoError(t, err)
		assert.True(t, match)

		match, err = conditions.Evaluate(expr, map[string]any{
			"user": map[string]any{"status": "400"},
		})
		assert.NoError(t, err)
		assert.False(t, match)
	})

	t.Run("nested path with NOT CONTAINS", func(t *testing.T) {
		c := Constraint{
			Property: "user.exclusions",
			Operator: models.ConstraintOperatorNOTCONTAINS,
			Value:    `"banned"`,
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)
		assert.NotNil(t, expr)

		match, err := conditions.Evaluate(expr, map[string]any{
			"user": map[string]any{"exclusions": []string{"active"}},
		})
		assert.NoError(t, err)
		assert.True(t, match)
	})

	t.Run("nested path validates correctly", func(t *testing.T) {
		c := Constraint{
			Property: "user.name",
			Operator: models.ConstraintOperatorEQ,
			Value:    `"Alice"`,
		}
		assert.NoError(t, c.Validate())
	})

	t.Run("nested path with missing key errors", func(t *testing.T) {
		c := Constraint{
			Property: "user.missing",
			Operator: models.ConstraintOperatorEQ,
			Value:    `"Alice"`,
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)

		_, err = conditions.Evaluate(expr, map[string]any{"user": map[string]any{"name": "Alice"}})
		assert.Error(t, err)
	})

	t.Run("deeply nested path", func(t *testing.T) {
		c := Constraint{
			Property: "a.b.c.d",
			Operator: models.ConstraintOperatorEQ,
			Value:    "42",
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)

		match, err := conditions.Evaluate(expr, map[string]any{
			"a": map[string]any{
				"b": map[string]any{
					"c": map[string]any{"d": float64(42)},
				},
			},
		})
		assert.NoError(t, err)
		assert.True(t, match)
	})

	t.Run("nested path in ConstraintArray", func(t *testing.T) {
		cs := ConstraintArray{
			{
				Property: "user.tier",
				Operator: models.ConstraintOperatorIN,
				Value:    `["premium", "enterprise"]`,
			},
			{
				Property: "user.age",
				Operator: models.ConstraintOperatorGT,
				Value:    "18",
			},
		}
		expr, err := cs.ToExpr()
		assert.NoError(t, err)

		match, err := conditions.Evaluate(expr, map[string]any{
			"user": map[string]any{"tier": "premium", "age": float64(25)},
		})
		assert.NoError(t, err)
		assert.True(t, match)

		match, err = conditions.Evaluate(expr, map[string]any{
			"user": map[string]any{"tier": "free", "age": float64(25)},
		})
		assert.NoError(t, err)
		assert.False(t, match)
	})
}

func TestConstraintToExpr_RegexEscaping(t *testing.T) {
	t.Parallel()
	// EREG with backslash sequences (the main fix)
	// These previously caused Go scanner "invalid char escape" errors
	t.Run("EREG with \\d pattern", func(t *testing.T) {
		c := Constraint{
			Property: "status",
			Operator: models.ConstraintOperatorEREG,
			Value:    `"\d+"`,
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)
		match, err := conditions.Evaluate(expr, map[string]any{"status": "123"})
		assert.NoError(t, err)
		assert.True(t, match)
		match, err = conditions.Evaluate(expr, map[string]any{"status": "abc"})
		assert.NoError(t, err)
		assert.False(t, match)
	})

	t.Run("EREG with \\. pattern (literal dot)", func(t *testing.T) {
		c := Constraint{
			Property: "email",
			Operator: models.ConstraintOperatorEREG,
			Value:    `".+@example\.com"`,
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)
		match, err := conditions.Evaluate(expr, map[string]any{"email": "user@example.com"})
		assert.NoError(t, err)
		assert.True(t, match)
		match, err = conditions.Evaluate(expr, map[string]any{"email": "user@exampleXcom"})
		assert.NoError(t, err)
		assert.False(t, match)
	})

	t.Run("EREG with \\w pattern (word chars)", func(t *testing.T) {
		c := Constraint{
			Property: "name",
			Operator: models.ConstraintOperatorEREG,
			Value:    `"\w+"`,
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)
		match, err := conditions.Evaluate(expr, map[string]any{"name": "hello"})
		assert.NoError(t, err)
		assert.True(t, match)
		match, err = conditions.Evaluate(expr, map[string]any{"name": "!!!"})
		assert.NoError(t, err)
		assert.False(t, match) // no word chars, \w+ has nothing to match
	})

	t.Run("EREG with \\s pattern (whitespace)", func(t *testing.T) {
		c := Constraint{
			Property: "text",
			Operator: models.ConstraintOperatorEREG,
			Value:    `"hello\sworld"`,
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)
		match, err := conditions.Evaluate(expr, map[string]any{"text": "hello world"})
		assert.NoError(t, err)
		assert.True(t, match)
	})

	t.Run("EREG with \\b pattern (word boundary)", func(t *testing.T) {
		c := Constraint{
			Property: "text",
			Operator: models.ConstraintOperatorEREG,
			Value:    `"\bword\b"`,
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)
		match, err := conditions.Evaluate(expr, map[string]any{"text": "word"})
		assert.NoError(t, err)
		assert.True(t, match)
	})

	// NEREG with backslash sequences
	t.Run("NEREG with \\d pattern", func(t *testing.T) {
		c := Constraint{
			Property: "status",
			Operator: models.ConstraintOperatorNEREG,
			Value:    `"\d+"`,
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)
		match, err := conditions.Evaluate(expr, map[string]any{"status": "abc"})
		assert.NoError(t, err)
		assert.True(t, match)
		match, err = conditions.Evaluate(expr, map[string]any{"status": "123"})
		assert.NoError(t, err)
		assert.False(t, match)
	})

	// Simple regex without backslashes should still work (regression check)
	t.Run("EREG simple pattern without backslash", func(t *testing.T) {
		c := Constraint{
			Property: "status",
			Operator: models.ConstraintOperatorEREG,
			Value:    `"^5[0-9][0-9]$"`,
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)
		match, err := conditions.Evaluate(expr, map[string]any{"status": "500"})
		assert.NoError(t, err)
		assert.True(t, match)
	})

	// Regex literal form (starts with /) should be unchanged
	t.Run("EREG with regex literal form", func(t *testing.T) {
		c := Constraint{
			Property: "status",
			Operator: models.ConstraintOperatorEREG,
			Value:    `/^5[0-9][0-9]$/`,
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)
		match, err := conditions.Evaluate(expr, map[string]any{"status": "500"})
		assert.NoError(t, err)
		assert.True(t, match)
	})

	// Pattern containing "/" falls back to string form
	t.Run("EREG with pattern containing slash", func(t *testing.T) {
		c := Constraint{
			Property: "path",
			Operator: models.ConstraintOperatorEREG,
			Value:    `"/api/v1/.+"`,
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)
		match, err := conditions.Evaluate(expr, map[string]any{"path": "/api/v1/users"})
		assert.NoError(t, err)
		assert.True(t, match)
	})

	// Variable reference as value (unchanged)
	t.Run("EREG with var ref value", func(t *testing.T) {
		c := Constraint{
			Property: "status",
			Operator: models.ConstraintOperatorEREG,
			Value:    `{pattern}`,
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)
		match, err := conditions.Evaluate(expr, map[string]any{
			"status":  "123",
			"pattern": `\d+`,
		})
		assert.NoError(t, err)
		assert.True(t, match)
	})

	// Trimmed value handling
	t.Run("EREG with trimmed value containing spaces", func(t *testing.T) {
		c := Constraint{
			Property: "status",
			Operator: models.ConstraintOperatorEREG,
			Value:    `  "\d+"  `,
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)
		match, err := conditions.Evaluate(expr, map[string]any{"status": "123"})
		assert.NoError(t, err)
		assert.True(t, match)
	})

	// Non-EREG operator should be unaffected
	t.Run("EQ operator unaffected by regex fix", func(t *testing.T) {
		c := Constraint{
			Property: "name",
			Operator: models.ConstraintOperatorEQ,
			Value:    `"Alice"`,
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)
		match, err := conditions.Evaluate(expr, map[string]any{"name": "Alice"})
		assert.NoError(t, err)
		assert.True(t, match)
	})

	// Multiple constraints with regex in ConstraintArray
	t.Run("ConstraintArray with regex patterns", func(t *testing.T) {
		cs := ConstraintArray{
			{
				Property: "email",
				Operator: models.ConstraintOperatorEREG,
				Value:    `".+@example\.com"`,
			},
			{
				Property: "status",
				Operator: models.ConstraintOperatorEREG,
				Value:    `"\d+"`,
			},
		}
		expr, err := cs.ToExpr()
		assert.NoError(t, err)
		match, err := conditions.Evaluate(expr, map[string]any{
			"email":  "user@example.com",
			"status": "200",
		})
		assert.NoError(t, err)
		assert.True(t, match)
		match, err = conditions.Evaluate(expr, map[string]any{
			"email":  "user@example.com",
			"status": "abc",
		})
		assert.NoError(t, err)
		assert.False(t, match)
	})
}
func TestCompareOperators_StringNotLexicographic(t *testing.T) {
	t.Parallel()
	compareOps := []struct {
		name     string
		operator string
	}{
		{"LT", models.ConstraintOperatorLT},
		{"LTE", models.ConstraintOperatorLTE},
		{"GT", models.ConstraintOperatorGT},
		{"GTE", models.ConstraintOperatorGTE},
	}

	for _, tc := range compareOps {
		tc := tc
		t.Run(tc.name+" requires numeric literals on both sides", func(t *testing.T) {
			c := Constraint{
				Property: "left",
				Operator: tc.operator,
				Value:    `"right"`,
			}
			expr, err := c.ToExpr()
			assert.NoError(t, err)
			_, err = conditions.Evaluate(expr, map[string]any{"left": "zzz"})
			assert.Error(t, err)
		})

		t.Run(tc.name+" errors when property resolves to string", func(t *testing.T) {
			c := Constraint{
				Property: "name",
				Operator: tc.operator,
				Value:    `5`,
			}
			expr, err := c.ToExpr()
			assert.NoError(t, err)
			_, err = conditions.Evaluate(expr, map[string]any{"name": "10"})
			assert.Error(t, err)
		})
	}

	t.Run("GT matches numeric property and threshold", func(t *testing.T) {
		c := Constraint{
			Property: "age",
			Operator: models.ConstraintOperatorGT,
			Value:    `18`,
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)
		match, err := conditions.Evaluate(expr, map[string]any{"age": float64(25)})
		assert.NoError(t, err)
		assert.True(t, match)
	})

	t.Run("EQ compares strings for equality", func(t *testing.T) {
		c := Constraint{
			Property: "region",
			Operator: models.ConstraintOperatorEQ,
			Value:    `"US"`,
		}
		expr, err := c.ToExpr()
		assert.NoError(t, err)
		match, err := conditions.Evaluate(expr, map[string]any{"region": "US"})
		assert.NoError(t, err)
		assert.True(t, match)
	})
}

const (
	testLargeListSize    = 24
	testNumThreshold     = 100
	testNumBelow         = 50
	testNumAbove         = 150
	testNumNegative      = -42
	testFloatThreshold   = 3.14
	testFloatBelow       = 2.71
	testFloatAbove       = 6.28
	testArraySecondIndex = 2
	testOutOfBoundsIndex = 99
)

func TestConstraintEvaluate_AllOperators(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		property  string
		operator  string
		value     string
		matchCtx  map[string]any
		noMatchCx map[string]any
	}{
		{
			name:      "EQ string",
			property:  "region",
			operator:  models.ConstraintOperatorEQ,
			value:     `"us-west"`,
			matchCtx:  map[string]any{"region": "us-west"},
			noMatchCx: map[string]any{"region": "us-east"},
		},
		{
			name:      "EQ number",
			property:  "score",
			operator:  models.ConstraintOperatorEQ,
			value:     "100",
			matchCtx:  map[string]any{"score": float64(testNumThreshold)},
			noMatchCx: map[string]any{"score": float64(testNumBelow)},
		},
		{
			name:      "EQ boolean",
			property:  "is_beta",
			operator:  models.ConstraintOperatorEQ,
			value:     "true",
			matchCtx:  map[string]any{"is_beta": true},
			noMatchCx: map[string]any{"is_beta": false},
		},
		{
			name:      "NEQ string",
			property:  "status",
			operator:  models.ConstraintOperatorNEQ,
			value:     `"banned"`,
			matchCtx:  map[string]any{"status": "active"},
			noMatchCx: map[string]any{"status": "banned"},
		},
		{
			name:      "NEQ number",
			property:  "score",
			operator:  models.ConstraintOperatorNEQ,
			value:     "100",
			matchCtx:  map[string]any{"score": float64(testNumAbove)},
			noMatchCx: map[string]any{"score": float64(testNumThreshold)},
		},
		{
			name:      "LT number",
			property:  "score",
			operator:  models.ConstraintOperatorLT,
			value:     "100",
			matchCtx:  map[string]any{"score": float64(testNumBelow)},
			noMatchCx: map[string]any{"score": float64(testNumThreshold)},
		},
		{
			name:      "LTE number",
			property:  "score",
			operator:  models.ConstraintOperatorLTE,
			value:     "100",
			matchCtx:  map[string]any{"score": float64(testNumThreshold)},
			noMatchCx: map[string]any{"score": float64(testNumAbove)},
		},
		{
			name:      "GT float",
			property:  "ratio",
			operator:  models.ConstraintOperatorGT,
			value:     "3.14",
			matchCtx:  map[string]any{"ratio": testFloatAbove},
			noMatchCx: map[string]any{"ratio": testFloatThreshold},
		},
		{
			name:      "GTE float",
			property:  "ratio",
			operator:  models.ConstraintOperatorGTE,
			value:     "3.14",
			matchCtx:  map[string]any{"ratio": testFloatThreshold},
			noMatchCx: map[string]any{"ratio": testFloatBelow},
		},
		{
			name:      "EREG regex",
			property:  "code",
			operator:  models.ConstraintOperatorEREG,
			value:     `"^ERR-\d{3}$"`,
			matchCtx:  map[string]any{"code": "ERR-404"},
			noMatchCx: map[string]any{"code": "OK-200"},
		},
		{
			name:      "NEREG regex",
			property:  "code",
			operator:  models.ConstraintOperatorNEREG,
			value:     `"^ERR-\d{3}$"`,
			matchCtx:  map[string]any{"code": "OK-200"},
			noMatchCx: map[string]any{"code": "ERR-500"},
		},
		{
			name:      "IN strings",
			property:  "tier",
			operator:  models.ConstraintOperatorIN,
			value:     `["gold", "platinum"]`,
			matchCtx:  map[string]any{"tier": "platinum"},
			noMatchCx: map[string]any{"tier": "silver"},
		},
		{
			name:      "IN numbers",
			property:  "bucket",
			operator:  models.ConstraintOperatorIN,
			value:     "[-42, 50, 100]",
			matchCtx:  map[string]any{"bucket": float64(testNumNegative)},
			noMatchCx: map[string]any{"bucket": float64(testNumAbove)},
		},
		{
			name:      "NOTIN strings",
			property:  "tier",
			operator:  models.ConstraintOperatorNOTIN,
			value:     `["blocked", "suspended"]`,
			matchCtx:  map[string]any{"tier": "active"},
			noMatchCx: map[string]any{"tier": "blocked"},
		},
		{
			name:      "NOTIN numbers",
			property:  "bucket",
			operator:  models.ConstraintOperatorNOTIN,
			value:     "[50, 100]",
			matchCtx:  map[string]any{"bucket": float64(testNumAbove)},
			noMatchCx: map[string]any{"bucket": float64(testNumBelow)},
		},
		{
			name:      "CONTAINS string slice",
			property:  "roles",
			operator:  models.ConstraintOperatorCONTAINS,
			value:     `"admin"`,
			matchCtx:  map[string]any{"roles": []string{"viewer", "admin"}},
			noMatchCx: map[string]any{"roles": []string{"viewer", "editor"}},
		},
		{
			name:      "CONTAINS any slice (JSON unmarshaled)",
			property:  "roles",
			operator:  models.ConstraintOperatorCONTAINS,
			value:     `"admin"`,
			matchCtx:  map[string]any{"roles": []any{"viewer", "admin"}},
			noMatchCx: map[string]any{"roles": []any{"viewer", "editor"}},
		},
		{
			name:      "NOTCONTAINS string slice",
			property:  "roles",
			operator:  models.ConstraintOperatorNOTCONTAINS,
			value:     `"banned"`,
			matchCtx:  map[string]any{"roles": []string{"viewer", "editor"}},
			noMatchCx: map[string]any{"roles": []string{"viewer", "banned"}},
		},
		{
			name:      "NOTCONTAINS any slice (JSON unmarshaled)",
			property:  "roles",
			operator:  models.ConstraintOperatorNOTCONTAINS,
			value:     `"banned"`,
			matchCtx:  map[string]any{"roles": []any{"viewer", "editor"}},
			noMatchCx: map[string]any{"roles": []any{"viewer", "banned"}},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := Constraint{
				Property: tc.property,
				Operator: tc.operator,
				Value:    tc.value,
			}
			expr, err := c.ToExpr()
			require.NoError(t, err)
			require.NotNil(t, expr)

			matched, err := conditions.Evaluate(expr, tc.matchCtx)
			require.NoError(t, err)
			assert.True(t, matched)

			matched, err = conditions.Evaluate(expr, tc.noMatchCx)
			require.NoError(t, err)
			assert.False(t, matched)
		})
	}
}

func TestConstraintEvaluate_SpecialKeysAndPaths(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		property  string
		operator  string
		value     string
		ctx       map[string]any
		wantMatch bool
		wantErr   bool
	}{
		{
			name:     "negative array index last element",
			property: "items[-1]",
			operator: models.ConstraintOperatorEQ,
			value:    `"last"`,
			ctx: map[string]any{
				"items": []any{"first", "middle", "last"},
			},
			wantMatch: true,
		},
		{
			name:     "negative array index second to last object field",
			property: "orders[-2].status",
			operator: models.ConstraintOperatorEQ,
			value:    `"shipped"`,
			ctx: map[string]any{
				"orders": []any{
					map[string]any{"status": "created"},
					map[string]any{"status": "shipped"},
					map[string]any{"status": "delivered"},
				},
			},
			wantMatch: true,
		},
		{
			name:     "negative array index out of bounds errors",
			property: "items[-99]",
			operator: models.ConstraintOperatorEQ,
			value:    `"x"`,
			ctx: map[string]any{
				"items": []any{"only"},
			},
			wantErr: true,
		},
		{
			name:      "single @ prefixed built-in style key",
			property:  "@ts_hour",
			operator:  models.ConstraintOperatorGTE,
			value:     "100",
			ctx:       map[string]any{"@ts_hour": float64(testNumThreshold)},
			wantMatch: true,
		},
		{
			name:      "multi-@ prefixed key (@@test)",
			property:  "@@test",
			operator:  models.ConstraintOperatorEQ,
			value:     `"ok"`,
			ctx:       map[string]any{"@@test": "ok"},
			wantMatch: true,
		},
		{
			name:      "triple-@ prefixed key",
			property:  "@@@meta",
			operator:  models.ConstraintOperatorNEQ,
			value:     `"other"`,
			ctx:       map[string]any{"@@@meta": "value"},
			wantMatch: true,
		},
		{
			name:      "hyphenated top-level key",
			property:  "x-request-id",
			operator:  models.ConstraintOperatorEQ,
			value:     `"req-123"`,
			ctx:       map[string]any{"x-request-id": "req-123"},
			wantMatch: true,
		},
		{
			name:      "composed key ({a}{b} resolves flat dotted key)",
			property:  "http-headers}{user-agent",
			operator:  models.ConstraintOperatorEQ,
			value:     `"Mozilla/5.0"`,
			ctx:       map[string]any{"http-headers.user-agent": "Mozilla/5.0"},
			wantMatch: true,
		},
		{
			name:      "composed key with numeric segment ({foo}{1})",
			property:  "metric}{1",
			operator:  models.ConstraintOperatorEQ,
			value:     "100",
			ctx:       map[string]any{"metric.1": float64(testNumThreshold)},
			wantMatch: true,
		},
		{
			name:     "nested path with @ prefix, nested map, and negative array index",
			property: "@http_ctx.tenants[-1].env_name",
			operator: models.ConstraintOperatorEQ,
			value:    `"prod-us"`,
			ctx: map[string]any{
				"@http_ctx": map[string]any{
					"tenants": []any{
						map[string]any{"env_name": "staging"},
						map[string]any{"env_name": "prod-us"},
					},
				},
			},
			wantMatch: true,
		},
		{
			name:     "composed key with @@ prefix and nested array index",
			property: "@@profile.tags[2]",
			operator: models.ConstraintOperatorEQ,
			value:    `"vip"`,
			ctx: map[string]any{
				"@@profile": map[string]any{
					"tags": []any{"free", "trial", "vip"},
				},
			},
			wantMatch: true,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := Constraint{
				Property: tc.property,
				Operator: tc.operator,
				Value:    tc.value,
			}
			expr, err := c.ToExpr()
			require.NoError(t, err)

			matched, err := conditions.Evaluate(expr, tc.ctx)
			if tc.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantMatch, matched)
		})
	}
}

func TestConstraintEvaluate_LargeInLists(t *testing.T) {
	t.Parallel()

	t.Run("large string IN and NOTIN lists (>16 items)", func(t *testing.T) {
		t.Parallel()
		items := make([]string, testLargeListSize)
		for i := 0; i < testLargeListSize; i++ {
			items[i] = fmt.Sprintf(`"item-%02d"`, i)
		}
		listVal := "[" + strings.Join(items, ", ") + "]"

		inExpr, err := (&Constraint{
			Property: "sku",
			Operator: models.ConstraintOperatorIN,
			Value:    listVal,
		}).ToExpr()
		require.NoError(t, err)

		notInExpr, err := (&Constraint{
			Property: "sku",
			Operator: models.ConstraintOperatorNOTIN,
			Value:    listVal,
		}).ToExpr()
		require.NoError(t, err)

		for _, probe := range []string{"item-00", "item-12", fmt.Sprintf("item-%02d", testLargeListSize-1)} {
			matched, evalErr := conditions.Evaluate(inExpr, map[string]any{"sku": probe})
			require.NoError(t, evalErr)
			assert.True(t, matched, "expected %s to match IN", probe)

			matched, evalErr = conditions.Evaluate(notInExpr, map[string]any{"sku": probe})
			require.NoError(t, evalErr)
			assert.False(t, matched, "expected %s not to match NOTIN", probe)
		}

		matched, err := conditions.Evaluate(inExpr, map[string]any{"sku": "item-missing"})
		require.NoError(t, err)
		assert.False(t, matched)

		matched, err = conditions.Evaluate(notInExpr, map[string]any{"sku": "item-missing"})
		require.NoError(t, err)
		assert.True(t, matched)
	})

	t.Run("large numeric IN and NOTIN lists (>16 items)", func(t *testing.T) {
		t.Parallel()
		nums := make([]string, testLargeListSize)
		for i := 0; i < testLargeListSize; i++ {
			nums[i] = fmt.Sprintf("%d", i*testArraySecondIndex+testNumNegative)
		}
		listVal := "[" + strings.Join(nums, ", ") + "]"

		inExpr, err := (&Constraint{
			Property: "bucket_id",
			Operator: models.ConstraintOperatorIN,
			Value:    listVal,
		}).ToExpr()
		require.NoError(t, err)

		notInExpr, err := (&Constraint{
			Property: "bucket_id",
			Operator: models.ConstraintOperatorNOTIN,
			Value:    listVal,
		}).ToExpr()
		require.NoError(t, err)

		probes := []float64{
			float64(testNumNegative),
			float64(0),
			float64((testLargeListSize-1)*testArraySecondIndex + testNumNegative),
		}
		for _, probe := range probes {
			matched, evalErr := conditions.Evaluate(inExpr, map[string]any{"bucket_id": probe})
			require.NoError(t, evalErr)
			assert.True(t, matched, "expected %v to match IN", probe)

			matched, evalErr = conditions.Evaluate(notInExpr, map[string]any{"bucket_id": probe})
			require.NoError(t, evalErr)
			assert.False(t, matched, "expected %v not to match NOTIN", probe)
		}

		matched, err := conditions.Evaluate(inExpr, map[string]any{"bucket_id": float64(testOutOfBoundsIndex)})
		require.NoError(t, err)
		assert.False(t, matched)

		matched, err = conditions.Evaluate(notInExpr, map[string]any{"bucket_id": float64(testOutOfBoundsIndex)})
		require.NoError(t, err)
		assert.True(t, matched)
	})
}

func TestConstraintArray_ShortCircuitAndErrors(t *testing.T) {
	t.Parallel()

	t.Run("short-circuits when first constraint is false", func(t *testing.T) {
		t.Parallel()
		cs := ConstraintArray{
			{
				Property: "country",
				Operator: models.ConstraintOperatorEQ,
				Value:    `"US"`,
			},
			{
				Property: "user.missing_nested_key",
				Operator: models.ConstraintOperatorGT,
				Value:    "100",
			},
		}
		expr, err := cs.ToExpr()
		require.NoError(t, err)

		// First constraint evaluates to false, so the missing key in the second constraint
		// must be short-circuited without returning an error.
		matched, err := conditions.Evaluate(expr, map[string]any{"country": "CA"})
		require.NoError(t, err)
		assert.False(t, matched)

		// When first constraint is true, the second constraint is evaluated and errors.
		_, err = conditions.Evaluate(expr, map[string]any{"country": "US"})
		assert.Error(t, err)
	})

	t.Run("missing, nil, and type-mismatch error paths", func(t *testing.T) {
		t.Parallel()
		errCases := []struct {
			name     string
			property string
			operator string
			value    string
			ctx      map[string]any
		}{
			{
				name:     "missing top-level key",
				property: "absent",
				operator: models.ConstraintOperatorEQ,
				value:    `"x"`,
				ctx:      map[string]any{"other": "y"},
			},
			{
				name:     "nil value for numeric GT",
				property: "score",
				operator: models.ConstraintOperatorGT,
				value:    "100",
				ctx:      map[string]any{"score": nil},
			},
			{
				name:     "nil value for string EQ",
				property: "name",
				operator: models.ConstraintOperatorEQ,
				value:    `"alice"`,
				ctx:      map[string]any{"name": nil},
			},
			{
				name:     "type mismatch string vs numeric GT",
				property: "score",
				operator: models.ConstraintOperatorGT,
				value:    "100",
				ctx:      map[string]any{"score": "not-a-number"},
			},
			{
				name:     "type mismatch bool vs numeric LTE",
				property: "score",
				operator: models.ConstraintOperatorLTE,
				value:    "100",
				ctx:      map[string]any{"score": true},
			},
			{
				name:     "type mismatch number vs regex EREG",
				property: "code",
				operator: models.ConstraintOperatorEREG,
				value:    `"\d+"`,
				ctx:      map[string]any{"code": float64(testNumThreshold)},
			},
			{
				name:     "type mismatch number vs CONTAINS",
				property: "tags",
				operator: models.ConstraintOperatorCONTAINS,
				value:    `"vip"`,
				ctx:      map[string]any{"tags": float64(testNumThreshold)},
			},
			{
				name:     "positive array index out of bounds",
				property: "items[99]",
				operator: models.ConstraintOperatorEQ,
				value:    `"x"`,
				ctx:      map[string]any{"items": []any{"a", "b"}},
			},
			{
				name:     "indexing non-slice property",
				property: "items[0]",
				operator: models.ConstraintOperatorEQ,
				value:    `"a"`,
				ctx:      map[string]any{"items": "not-a-slice"},
			},
			{
				name:     "traversing through nil nested map",
				property: "user.profile.name",
				operator: models.ConstraintOperatorEQ,
				value:    `"alice"`,
				ctx:      map[string]any{"user": map[string]any{"profile": nil}},
			},
		}

		for _, tc := range errCases {
			tc := tc
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				expr, err := (&Constraint{
					Property: tc.property,
					Operator: tc.operator,
					Value:    tc.value,
				}).ToExpr()
				require.NoError(t, err)

				_, err = conditions.Evaluate(expr, tc.ctx)
				assert.Error(t, err)
			})
		}
	})
}

var allConstraintOperators = []string{
	models.ConstraintOperatorEQ,
	models.ConstraintOperatorNEQ,
	models.ConstraintOperatorLT,
	models.ConstraintOperatorLTE,
	models.ConstraintOperatorGT,
	models.ConstraintOperatorGTE,
	models.ConstraintOperatorEREG,
	models.ConstraintOperatorNEREG,
	models.ConstraintOperatorIN,
	models.ConstraintOperatorNOTIN,
	models.ConstraintOperatorCONTAINS,
	models.ConstraintOperatorNOTCONTAINS,
}

func decodeFuzzContext(contextJSON string) map[string]any {
	var ctx map[string]any
	if err := json.Unmarshal([]byte(contextJSON), &ctx); err == nil && ctx != nil {
		return ctx
	}
	return map[string]any{}
}

func FuzzConstraintToExprAndEvaluate(f *testing.F) {
	seeds := []struct {
		property string
		operator string
		value    string
		ctxJSON  string
	}{
		{"dl_state", models.ConstraintOperatorEQ, `"CA"`, `{"dl_state":"CA"}`},
		{"dl_state", models.ConstraintOperatorNEQ, `"NY"`, `{"dl_state":"CA"}`},
		{"age", models.ConstraintOperatorLT, "18", `{"age":15}`},
		{"age", models.ConstraintOperatorLTE, "18", `{"age":18}`},
		{"age", models.ConstraintOperatorGT, "18", `{"age":25}`},
		{"age", models.ConstraintOperatorGTE, "18", `{"age":18.5}`},
		{"status", models.ConstraintOperatorEREG, `"\d+"`, `{"status":"503"}`},
		{"status", models.ConstraintOperatorNEREG, `"/^5[0-9]{2}$/"`, `{"status":"200"}`},
		{"tier", models.ConstraintOperatorIN, `["free","pro","enterprise"]`, `{"tier":"pro"}`},
		{"tier", models.ConstraintOperatorNOTIN, `[1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18]`, `{"tier":17}`},
		{"tags", models.ConstraintOperatorCONTAINS, `"beta"`, `{"tags":["alpha","beta"]}`},
		{"email", models.ConstraintOperatorNOTCONTAINS, `"@spam.com"`, `{"email":"a@b.com"}`},
		{"user.items[-1].name", models.ConstraintOperatorEQ, `"last"`, `{"user":{"items":[{"name":"first"},{"name":"last"}]}}`},
		{"@@test", models.ConstraintOperatorEQ, `"ok"`, `{"@@test":"ok"}`},
		{"x-request-id", models.ConstraintOperatorEQ, `"abc-123"`, `{"x-request-id":"abc-123"}`},
		{"@http_header.x-env", models.ConstraintOperatorEQ, `"prod"`, `{"@http_header":{"x-env":"prod"}}`},
		{"missing", models.ConstraintOperatorEQ, `"x"`, `{"missing":null}`},
		{"", models.ConstraintOperatorEQ, "", `{}`},
		{"bad.prop", "INVALID_OP", `"x"`, `{}`},
		{"prop", models.ConstraintOperatorEREG, `"[unclosed"`, `{"prop":"abc"}`},
	}

	for _, s := range seeds {
		f.Add(s.property, s.operator, s.value, s.ctxJSON)
	}

	f.Fuzz(func(t *testing.T, property, operator, value, contextJSON string) {
		c := Constraint{
			Property: property,
			Operator: operator,
			Value:    value,
		}
		expr, err := c.ToExpr()
		if err != nil {
			if expr != nil {
				t.Fatalf("ToExpr returned non-nil expr with error: %v", err)
			}
			return
		}
		if expr == nil {
			t.Fatalf("ToExpr returned nil expr without error for %+v", c)
		}

		ctx := decodeFuzzContext(contextJSON)
		match1, err1 := conditions.Evaluate(expr, ctx)
		match2, err2 := conditions.Evaluate(expr, ctx)

		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("inconsistent error across repeated evaluations: err1=%v err2=%v", err1, err2)
		}
		if err1 == nil && match1 != match2 {
			t.Fatalf("inconsistent match across repeated evaluations: match1=%v match2=%v", match1, match2)
		}
	})
}

func FuzzConstraintArrayToExprAndEvaluate(f *testing.F) {
	const (
		opIdxEQ       = uint8(0)
		opIdxNEQ      = uint8(1)
		opIdxGT       = uint8(4)
		opIdxEREG     = uint8(6)
		opIdxIN       = uint8(8)
		opIdxCONTAINS = uint8(10)
	)

	f.Add(opIdxEQ, "user.tier", `"pro"`, opIdxGT, "user.age", "18", `{"user":{"tier":"pro","age":25}}`)
	f.Add(opIdxEQ, "country", `"US"`, opIdxGT, "missing.key", "10", `{"country":"CA"}`)
	f.Add(opIdxIN, "bucket", "[1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17]", opIdxEREG, "@@code", `"\d+"`, `{"bucket":17,"@@code":"42"}`)
	f.Add(opIdxCONTAINS, "x-tags", `"vip"`, opIdxNEQ, "items[-1]", `"blocked"`, `{"x-tags":["vip"],"items":["ok"]}`)

	f.Fuzz(func(t *testing.T, op1Idx uint8, prop1, val1 string, op2Idx uint8, prop2, val2, contextJSON string) {
		op1 := allConstraintOperators[int(op1Idx)%len(allConstraintOperators)]
		op2 := allConstraintOperators[int(op2Idx)%len(allConstraintOperators)]

		cs := ConstraintArray{
			{Property: prop1, Operator: op1, Value: val1},
			{Property: prop2, Operator: op2, Value: val2},
		}
		expr, err := cs.ToExpr()
		if err != nil {
			if expr != nil {
				t.Fatalf("ConstraintArray.ToExpr returned non-nil expr with error: %v", err)
			}
			return
		}
		if expr == nil {
			t.Fatalf("ConstraintArray.ToExpr returned nil expr without error for %+v", cs)
		}

		ctx := decodeFuzzContext(contextJSON)
		match1, err1 := conditions.Evaluate(expr, ctx)
		match2, err2 := conditions.Evaluate(expr, ctx)

		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("inconsistent error across repeated evaluations: err1=%v err2=%v", err1, err2)
		}
		if err1 == nil && match1 != match2 {
			t.Fatalf("inconsistent match across repeated evaluations: match1=%v match2=%v", match1, match2)
		}
	})
}
