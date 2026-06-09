package cache

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeTable struct {
	items    []string
	setCalls int
	count    int
}

func (f *fakeTable) SetItems(items []string) { f.items = items; f.setCalls++ }
func (f *fakeTable) ItemCount() int          { return f.count }

func strID(s string) string { return s }

func TestApplyResult(t *testing.T) {
	db, err := NewTestDB()
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()
	c := NewTyped(db, "svc", "r", "p", strID, strID, 300)
	sentinel := errors.New("boom")

	t.Run("success sets items, saves, returns no error", func(t *testing.T) {
		tbl := &fakeTable{count: 0}
		got := ApplyResult(ctx, tbl, c, []string{"a", "b"}, nil)
		assert.NoError(t, got)
		assert.Equal(t, []string{"a", "b"}, tbl.items)
		cached, ok := c.Load(ctx)
		assert.True(t, ok)
		assert.ElementsMatch(t, []string{"a", "b"}, cached)
	})

	t.Run("error with data present keeps stale (no error, no SetItems)", func(t *testing.T) {
		tbl := &fakeTable{count: 2}
		got := ApplyResult(ctx, tbl, c, nil, sentinel)
		assert.NoError(t, got)
		assert.Equal(t, 0, tbl.setCalls)
	})

	t.Run("error with no data surfaces the error", func(t *testing.T) {
		tbl := &fakeTable{count: 0}
		got := ApplyResult(ctx, tbl, c, nil, sentinel)
		assert.Equal(t, sentinel, got)
	})
}
