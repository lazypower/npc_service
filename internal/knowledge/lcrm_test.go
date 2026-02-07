package knowledge

import (
	"testing"
)

func TestResolutionMemoryIsEligible(t *testing.T) {
	tests := []struct {
		name     string
		entities []string
		eligible bool
	}{
		{"empty", nil, false},
		{"empty slice", []string{}, false},
		{"single entity", []string{"beshat"}, true},
		{"multiple entities", []string{"beshat", "thren"}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &ResolutionMemory{LastResolvedEntities: tt.entities}
			if got := m.IsEligible(); got != tt.eligible {
				t.Errorf("IsEligible() = %v, want %v", got, tt.eligible)
			}
		})
	}
}

func TestResolutionMemoryGetSingleEntity(t *testing.T) {
	tests := []struct {
		name     string
		entities []string
		want     string
	}{
		{"empty", nil, ""},
		{"single", []string{"beshat"}, "beshat"},
		{"multiple", []string{"beshat", "thren"}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &ResolutionMemory{LastResolvedEntities: tt.entities}
			if got := m.GetSingleEntity(); got != tt.want {
				t.Errorf("GetSingleEntity() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestResolutionMemoryClear(t *testing.T) {
	m := &ResolutionMemory{LastResolvedEntities: []string{"beshat"}}
	m.Clear()
	if len(m.LastResolvedEntities) != 0 {
		t.Error("Clear() did not empty LastResolvedEntities")
	}
}

func TestResolutionMemorySet(t *testing.T) {
	m := &ResolutionMemory{}
	m.Set([]string{"thren"})
	if len(m.LastResolvedEntities) != 1 || m.LastResolvedEntities[0] != "thren" {
		t.Errorf("Set() failed: got %v", m.LastResolvedEntities)
	}
}
