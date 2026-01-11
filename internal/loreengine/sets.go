package loreengine

// stringSet is a helper for detecting duplicates.
type stringSet map[string]bool

// newStringSet creates a new string set.
func newStringSet() stringSet {
	return make(stringSet)
}

// add returns true if the value was added (new), false if it was a duplicate.
func (s stringSet) add(val string) bool {
	if s[val] {
		return false
	}
	s[val] = true
	return true
}

// contains returns true if the value is in the set.
func (s stringSet) contains(val string) bool {
	return s[val]
}
