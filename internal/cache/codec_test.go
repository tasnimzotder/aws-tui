package cache

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ReplaceResources must make the cached set exactly match the fresh set, so
// resources that no longer exist upstream don't linger as stale rows.
func TestReplaceResources(t *testing.T) {
	db, err := NewTestDB()
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()

	require.NoError(t, db.UpsertResources(ctx, "ec2", "r", "p",
		[]Resource{{ID: "a", Name: "a", Data: "{}"}, {ID: "b", Name: "b", Data: "{}"}}, 300))

	require.NoError(t, db.ReplaceResources(ctx, "ec2", "r", "p",
		[]Resource{{ID: "b", Name: "b2", Data: "{}"}, {ID: "c", Name: "c", Data: "{}"}}, 300))

	got, err := db.GetResources(ctx, "ec2", "r", "p")
	require.NoError(t, err)
	ids := map[string]bool{}
	for _, r := range got {
		ids[r.ID] = true
	}
	assert.Equal(t, map[string]bool{"b": true, "c": true}, ids, "removed resource 'a' should be gone")
}

type codecItem struct {
	ID   string
	Name string
	Tags map[string]string
}

func TestEncodeDecodeRoundTrip(t *testing.T) {
	items := []codecItem{
		{ID: "1", Name: "alpha", Tags: map[string]string{"env": "prod"}},
		{ID: "2", Name: "beta"},
	}

	resources, err := Encode(items,
		func(i codecItem) string { return i.ID },
		func(i codecItem) string { return i.Name },
	)
	require.NoError(t, err)
	require.Len(t, resources, 2)
	assert.Equal(t, "1", resources[0].ID)
	assert.Equal(t, "alpha", resources[0].Name)

	out, err := Decode[codecItem](resources)
	require.NoError(t, err)
	assert.Equal(t, items, out)
}

func TestDecodeBadDataErrors(t *testing.T) {
	_, err := Decode[codecItem]([]Resource{{ID: "1", Name: "x", Data: "{not json"}})
	assert.Error(t, err)
}
