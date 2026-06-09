package cache

import "encoding/json"

// Encode serializes a slice of items into cache Resources, using idFn/nameFn to
// derive each resource's ID and display name. The item itself is stored as JSON
// in Data.
func Encode[T any](items []T, idFn, nameFn func(T) string) ([]Resource, error) {
	out := make([]Resource, 0, len(items))
	for _, it := range items {
		data, err := json.Marshal(it)
		if err != nil {
			return nil, err
		}
		out = append(out, Resource{ID: idFn(it), Name: nameFn(it), Data: string(data)})
	}
	return out, nil
}

// Decode deserializes cache Resources back into a slice of T.
func Decode[T any](resources []Resource) ([]T, error) {
	out := make([]T, 0, len(resources))
	for _, r := range resources {
		var it T
		if err := json.Unmarshal([]byte(r.Data), &it); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, nil
}
