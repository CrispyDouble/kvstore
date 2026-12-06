// Package index implements the in-memory index used by the key-value store.
//
// The assignment forbids relying on the language's built-in map type, so the
// index is a hand-written ordered structure: two parallel slices (keys and
// values) kept sorted by key. Lookups use binary search (O(log n)); inserts
// and deletes shift elements (O(n)). Keeping keys sorted makes lexicographic
// RANGE queries trivial and deterministic.
package index

// Index is an ordered string-keyed index holding values of type V.
// The zero value is an empty, ready-to-use index.
type Index[V any] struct {
	keys []string
	vals []V
}

// New returns an empty index.
func New[V any]() *Index[V] {
	return &Index[V]{}
}

// search returns the position of key and whether it is present. When the key
// is absent, the position is where it would have to be inserted.
func (ix *Index[V]) search(key string) (int, bool) {
	lo, hi := 0, len(ix.keys)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if ix.keys[mid] < key {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo, lo < len(ix.keys) && ix.keys[lo] == key
}

// Get returns the value stored for key and whether it was found.
func (ix *Index[V]) Get(key string) (V, bool) {
	if i, ok := ix.search(key); ok {
		return ix.vals[i], true
	}
	var zero V
	return zero, false
}

// Set stores val under key, replacing any previous value ("last write wins").
// It reports whether key was newly inserted.
func (ix *Index[V]) Set(key string, val V) bool {
	i, ok := ix.search(key)
	if ok {
		ix.vals[i] = val
		return false
	}
	var zero V
	ix.keys = append(ix.keys, "")
	ix.vals = append(ix.vals, zero)
	copy(ix.keys[i+1:], ix.keys[i:])
	copy(ix.vals[i+1:], ix.vals[i:])
	ix.keys[i] = key
	ix.vals[i] = val
	return true
}

// Delete removes key and reports whether it was present.
func (ix *Index[V]) Delete(key string) bool {
	i, ok := ix.search(key)
	if !ok {
		return false
	}
	var zero V
	copy(ix.keys[i:], ix.keys[i+1:])
	copy(ix.vals[i:], ix.vals[i+1:])
	ix.keys = ix.keys[:len(ix.keys)-1]
	ix.vals[len(ix.vals)-1] = zero // release reference for the GC
	ix.vals = ix.vals[:len(ix.vals)-1]
	return true
}

// Len returns the number of keys in the index.
func (ix *Index[V]) Len() int {
	return len(ix.keys)
}

// Clear removes every key.
func (ix *Index[V]) Clear() {
	ix.keys = nil
	ix.vals = nil
}

// Each calls fn for every key/value pair in ascending key order.
// Iteration stops early if fn returns false.
func (ix *Index[V]) Each(fn func(key string, val V) bool) {
	for i, k := range ix.keys {
		if !fn(k, ix.vals[i]) {
			return
		}
	}
}

// Range calls fn, in ascending order, for every key k with start <= k <= end.
// An empty start means "from the first key"; an empty end means "to the last
// key". Iteration stops early if fn returns false.
func (ix *Index[V]) Range(start, end string, fn func(key string, val V) bool) {
	i := 0
	if start != "" {
		i, _ = ix.search(start)
	}
	for ; i < len(ix.keys); i++ {
		if end != "" && ix.keys[i] > end {
			return
		}
		if !fn(ix.keys[i], ix.vals[i]) {
			return
		}
	}
}

// Clone returns a copy of the index. Each value is passed through copyVal,
// which lets callers deep-copy values that contain references.
func (ix *Index[V]) Clone(copyVal func(V) V) *Index[V] {
	c := &Index[V]{
		keys: make([]string, len(ix.keys)),
		vals: make([]V, len(ix.vals)),
	}
	copy(c.keys, ix.keys)
	for i, v := range ix.vals {
		c.vals[i] = copyVal(v)
	}
	return c
}
