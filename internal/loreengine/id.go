package loreengine

import "regexp"

// idPattern matches valid IDs: lowercase letters, digits, and hyphens, starting with a letter.
var idPattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// isValidID returns true if the ID matches the required format.
func isValidID(id string) bool {
	if id == "" {
		return false
	}
	return idPattern.MatchString(id)
}
