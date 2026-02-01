package metadata

import "testing"

func TestResolveNounNameHint(t *testing.T) {
	tests := []struct {
		name            string
		headingPath     []string
		firstProperNoun string
		topLevelTitle   string
		expected        string
	}{
		{
			name:            "priority 1: heading with capitalized token",
			headingPath:     []string{"Chapter 1", "Luo Ji"},
			firstProperNoun: "Trisolaris",
			topLevelTitle:   "The Dark Forest",
			expected:        "Luo",
		},
		{
			name:            "priority 2: first proper noun",
			headingPath:     []string{"chapter 1", "section a"},
			firstProperNoun: "Trisolaris",
			topLevelTitle:   "The Dark Forest",
			expected:        "Trisolaris",
		},
		{
			name:            "priority 3: top-level title",
			headingPath:     []string{},
			firstProperNoun: "",
			topLevelTitle:   "The Dark Forest",
			expected:        "Dark",
		},
		{
			name:            "priority 4: no hint available",
			headingPath:     []string{},
			firstProperNoun: "",
			topLevelTitle:   "",
			expected:        "",
		},
		{
			name:            "exclude common articles",
			headingPath:     []string{"The Battle of the Dark Forest"},
			firstProperNoun: "",
			topLevelTitle:   "",
			expected:        "Battle",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ResolveNounNameHint(tt.headingPath, tt.firstProperNoun, tt.topLevelTitle)
			if result != tt.expected {
				t.Errorf("expected %q, got %q", tt.expected, result)
			}
		})
	}
}
