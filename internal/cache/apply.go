package cache

import "context"

// ItemTable is the minimal table surface ApplyResult needs. *ui.TableView[T]
// satisfies it structurally.
type ItemTable[T any] interface {
	SetItems([]T)
	ItemCount() int
}

// ApplyResult applies a fetch result to a table and cache with consistent
// stale-while-revalidate semantics, and returns the error the caller should
// display (nil to clear/keep the current view):
//
//   - success: replace the table's items and write them to the cache.
//   - failure with data already shown: keep the stale data, surface no error.
//   - failure with nothing shown: surface the error.
//
// ItemCount is unfiltered, so an active filter that happens to match nothing
// does not cause a transient fetch error to hide real data.
func ApplyResult[T any](ctx context.Context, tbl ItemTable[T], c *Typed[T], items []T, fetchErr error) error {
	if fetchErr != nil {
		if tbl.ItemCount() == 0 {
			return fetchErr
		}
		return nil
	}
	tbl.SetItems(items)
	c.Save(ctx, items)
	return nil
}
