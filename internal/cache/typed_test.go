package cache

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type typedItem struct {
	ID   string
	Name string
}

func newTypedItemCache(db *DB) *Typed[typedItem] {
	return NewTyped(db, "svc", "r", "p",
		func(i typedItem) string { return i.ID },
		func(i typedItem) string { return i.Name },
		300,
	)
}

func TestTyped_SaveThenLoad(t *testing.T) {
	db, err := NewTestDB()
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()
	c := newTypedItemCache(db)

	c.Save(ctx, []typedItem{{ID: "1", Name: "a"}, {ID: "2", Name: "b"}})

	got, ok := c.Load(ctx)
	require.True(t, ok)
	assert.ElementsMatch(t, []typedItem{{ID: "1", Name: "a"}, {ID: "2", Name: "b"}}, got)
}

func TestTyped_LoadMissReturnsFalse(t *testing.T) {
	db, err := NewTestDB()
	require.NoError(t, err)
	defer db.Close()
	c := newTypedItemCache(db)

	_, ok := c.Load(context.Background())
	assert.False(t, ok)
}

func TestTyped_SaveReplacesPreviousSet(t *testing.T) {
	db, err := NewTestDB()
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()
	c := newTypedItemCache(db)

	c.Save(ctx, []typedItem{{ID: "1", Name: "a"}})
	c.Save(ctx, []typedItem{{ID: "2", Name: "b"}})

	got, _ := c.Load(ctx)
	assert.Equal(t, []typedItem{{ID: "2", Name: "b"}}, got)
}

// A nil DB makes every operation a no-op so plugins need no nil checks.
func TestTyped_NilDBIsNoOp(t *testing.T) {
	c := newTypedItemCache(nil)
	require.NotPanics(t, func() {
		c.Save(context.Background(), []typedItem{{ID: "1", Name: "a"}})
		_, ok := c.Load(context.Background())
		assert.False(t, ok)
	})
}
