package api

// unique returns a deduplicated copy of in, preserving first-occurrence order.
// Zero values are excluded. T must be comparable.
func unique[T comparable](in []T) []T {
	seen := map[T]struct{}{}
	var zero T
	out := []T{}
	for _, v := range in {
		if v == zero {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}
