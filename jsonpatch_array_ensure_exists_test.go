package jsonpatch

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// EnsureExists on an Array-semantics (ordered) collection replaces it whole: a
// declared list that differs in content or order becomes the list, an empty
// declaration included.

var ensureExistsArrayCollections = Collections{Arrays: []Path{"$.items"}}

// applyItemsPatch applies the patch to the list: a replace of /items sets it
// whole; any other operation fails the test.
func applyItemsPatch(t *testing.T, base []any, patch []JsonPatchOperation) []any {
	t.Helper()
	var doc any
	raw, _ := json.Marshal(base)
	require.NoError(t, json.Unmarshal(raw, &doc))
	list, _ := doc.([]any)
	if list == nil {
		list = []any{}
	}
	for _, op := range patch {
		require.Equal(t, "replace", op.Operation, "an ordered list is only replaced whole (%s %s)", op.Operation, op.Path)
		require.Equal(t, "/items", op.Path, "an ordered list is replaced at its own path")
		raw, _ := json.Marshal(op.Value)
		var next []any
		require.NoError(t, json.Unmarshal(raw, &next))
		list = next
	}
	return list
}

func ensureExistsArray(t *testing.T, actual, desired []any) []any {
	t.Helper()
	a, _ := json.Marshal(map[string]any{"items": actual})
	d, _ := json.Marshal(map[string]any{"items": desired})
	patch, err := CreatePatch(a, d, ensureExistsArrayCollections, nil, PatchStrategyEnsureExists)
	require.NoError(t, err)
	return applyItemsPatch(t, actual, patch)
}

func obj(id, port string) map[string]any { return map[string]any{"Id": id, "Port": port} }

func TestArrayEnsureExists_ReplacesWholeList(t *testing.T) {
	cases := []struct {
		name            string
		actual, desired []any
		want            []any
	}{
		{"same length", []any{"80"}, []any{"443"}, []any{"443"}},
		{"longer declaration", []any{"80"}, []any{"443", "8443"}, []any{"443", "8443"}},
		{"shorter declaration drops the rest", []any{"80", "8080"}, []any{"443"}, []any{"443"}},
		{"reordered", []any{"a", "b"}, []any{"b", "a"}, []any{"b", "a"}},
		{"equal list is no change", []any{"a", "b"}, []any{"a", "b"}, []any{"a", "b"}},
		{"empty actual", []any{}, []any{"a", "b"}, []any{"a", "b"}},
		{"empty declaration empties the list", []any{"a", "b"}, []any{}, []any{}},
		{"objects", []any{obj("1", "80"), obj("2", "81")}, []any{obj("1", "443")}, []any{obj("1", "443")}},
		{"an item changing kind", []any{map[string]any{"a": "1"}, "keep"}, []any{nil}, []any{nil}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, fmt.Sprint(c.want), fmt.Sprint(ensureExistsArray(t, c.actual, c.desired)))
		})
	}
}

// Randomised: for any actual and declared lists, the result is the declared
// list, in one replace at most.
func TestArrayEnsureExists_RandomListsReplaceWhole(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	universe := []any{"a", "b", "c", "d"}
	draw := func() []any {
		n := rng.Intn(5)
		out := make([]any, 0, n)
		for i := 0; i < n; i++ {
			out = append(out, universe[rng.Intn(len(universe))])
		}
		return out
	}
	for run := 0; run < 5000; run++ {
		actual, desired := draw(), draw()
		want := desired
		got := ensureExistsArray(t, actual, desired)
		require.Equal(t, fmt.Sprint(want), fmt.Sprint(got), "actual %v desired %v", actual, desired)
	}
}

// EnsureExists on an unordered (set) collection appends the missing members,
// each at a position that exists when the operations apply in order.
func TestSetEnsureExists_AppendsMissingMembersAtValidPositions(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	universe := []any{"a", "b", "c", "d", "e"}
	draw := func() []any {
		n := rng.Intn(5)
		out := make([]any, 0, n)
		for i := 0; i < n; i++ {
			out = append(out, universe[rng.Intn(len(universe))])
		}
		return out
	}
	for run := 0; run < 5000; run++ {
		actual, desired := draw(), draw()
		a, _ := json.Marshal(map[string]any{"items": actual})
		d, _ := json.Marshal(map[string]any{"items": desired})
		patch, err := CreatePatch(a, d, Collections{}, nil, PatchStrategyEnsureExists)
		require.NoError(t, err)
		list := append([]any(nil), actual...)
		for _, op := range patch {
			require.Equal(t, "add", op.Operation, "a set only gains members (actual %v desired %v)", actual, desired)
			require.True(t, strings.HasPrefix(op.Path, "/items/"), op.Path)
			idx := strings.TrimPrefix(op.Path, "/items/")
			if idx == "-" {
				list = append(list, op.Value)
				continue
			}
			var i int
			_, err := fmt.Sscan(idx, &i)
			require.NoError(t, err)
			require.LessOrEqual(t, i, len(list), "add at %s on a list of length %d (actual %v desired %v patch %v)", op.Path, len(list), actual, desired, patch)
			list = append(list, nil)
			copy(list[i+1:], list[i:])
			list[i] = op.Value
		}
		have := map[any]bool{}
		for _, v := range list {
			have[v] = true
		}
		for _, v := range desired {
			require.True(t, have[v], "declared member %v missing (actual %v desired %v)", v, actual, desired)
		}
		for i, v := range actual {
			require.Equal(t, v, list[i], "existing members keep their positions (actual %v desired %v)", actual, desired)
		}
	}
}

// An ordered list equal to the declared one is no change, nulls included.
func TestArrayEnsureExists_EqualListWithNullsIsNoChange(t *testing.T) {
	for _, items := range [][]any{{nil}, {map[string]any{"a": nil}}, {"x", nil}} {
		doc, _ := json.Marshal(map[string]any{"items": items})
		patch, err := CreatePatch(doc, doc, ensureExistsArrayCollections, nil, PatchStrategyEnsureExists)
		require.NoError(t, err)
		assert.Empty(t, patch, "items %v", items)
	}
}

// A key present with null differs from an absent key.
func TestMatchesValue_NullKeyDiffersFromAbsentKey(t *testing.T) {
	assert.False(t, matchesValue(map[string]any{"a": 1.0}, map[string]any{"a": 1.0, "b": nil}, false))
	assert.False(t, matchesValue(map[string]any{"a": 1.0, "b": nil}, map[string]any{"a": 1.0}, false))
	assert.True(t, matchesValue(map[string]any{"a": 1.0, "b": nil}, map[string]any{"a": 1.0, "b": nil}, false))
	assert.False(t, matchesValue(map[string]any{"a": nil}, map[string]any{"b": nil}, false))
}
