package loreengine

import (
	"os"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestValidateRequiredFields(t *testing.T) {
	tests := []struct {
		name     string
		entity   Entity
		wantCode ErrorCode
		wantPath string
	}{
		{
			name:     "missing id",
			entity:   Entity{Name: "Test", World: "world", Domain: "domain", Category: "category", Summary: SummarySection{OneLiner: "test", Paragraph: "test"}},
			wantCode: ErrIDEmpty,
			wantPath: "id",
		},
		{
			name:     "invalid id format",
			entity:   Entity{ID: "Invalid-ID", Name: "Test", World: "world", Domain: "domain", Category: "category", Summary: SummarySection{OneLiner: "test", Paragraph: "test"}},
			wantCode: ErrIDInvalid,
			wantPath: "id",
		},
		{
			name:     "missing name",
			entity:   Entity{ID: "test", World: "world", Domain: "domain", Category: "category", Summary: SummarySection{OneLiner: "test", Paragraph: "test"}},
			wantCode: ErrNameEmpty,
			wantPath: "name",
		},
		{
			name:     "missing world",
			entity:   Entity{ID: "test", Name: "Test", Domain: "domain", Category: "category", Summary: SummarySection{OneLiner: "test", Paragraph: "test"}},
			wantCode: ErrWorldEmpty,
			wantPath: "world",
		},
		{
			name:     "missing domain",
			entity:   Entity{ID: "test", Name: "Test", World: "world", Category: "category", Summary: SummarySection{OneLiner: "test", Paragraph: "test"}},
			wantCode: ErrDomainEmpty,
			wantPath: "domain",
		},
		{
			name:     "missing category",
			entity:   Entity{ID: "test", Name: "Test", World: "world", Domain: "domain", Summary: SummarySection{OneLiner: "test", Paragraph: "test"}},
			wantCode: ErrCategoryEmpty,
			wantPath: "category",
		},
		{
			name:     "missing summary one_liner",
			entity:   Entity{ID: "test", Name: "Test", World: "world", Domain: "domain", Category: "category", Summary: SummarySection{Paragraph: "test"}},
			wantCode: ErrSummaryOneLinerEmpty,
			wantPath: "summary.one_liner",
		},
		{
			name:     "missing summary paragraph",
			entity:   Entity{ID: "test", Name: "Test", World: "world", Domain: "domain", Category: "category", Summary: SummarySection{OneLiner: "test"}},
			wantCode: ErrSummaryParagraphEmpty,
			wantPath: "summary.paragraph",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errs := ValidateEntity(&tt.entity)
			if len(errs) == 0 {
				t.Fatalf("expected validation error, got none")
			}

			found := false
			for _, err := range errs {
				if err.Code == tt.wantCode && err.Path == tt.wantPath {
					found = true
					break
				}
			}

			if !found {
				t.Errorf("expected error code %s at path %s, got errors: %+v", tt.wantCode, tt.wantPath, errs)
			}
		})
	}
}

func TestEntityRoundTripYAML(t *testing.T) {
	tests := []struct {
		name     string
		yamlFile string
	}{
		{
			name:     "threadscar",
			yamlFile: "../../testdata/loreengine/valid/threadscar.yaml",
		},
		{
			name:     "arkanthys",
			yamlFile: "../../testdata/loreengine/valid/arkanthys.yaml",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Load YAML
			data, err := os.ReadFile(tt.yamlFile)
			if err != nil {
				t.Fatalf("failed to read file: %v", err)
			}

			// Unmarshal
			var entity Entity
			if err := yaml.Unmarshal(data, &entity); err != nil {
				t.Fatalf("failed to unmarshal: %v", err)
			}

			// Validate
			errs := ValidateEntity(&entity)
			if len(errs) > 0 {
				t.Errorf("validation errors after loading: %+v", errs)
			}

			// Normalize
			NormalizeEntity(&entity)

			// Validate again after normalization
			errs = ValidateEntity(&entity)
			if len(errs) > 0 {
				t.Errorf("validation errors after normalization: %+v", errs)
			}

			// Marshal back to YAML
			output, err := yaml.Marshal(&entity)
			if err != nil {
				t.Fatalf("failed to marshal: %v", err)
			}

			// Unmarshal again
			var entity2 Entity
			if err := yaml.Unmarshal(output, &entity2); err != nil {
				t.Fatalf("failed to unmarshal round-trip: %v", err)
			}

			// Validate round-trip result
			errs = ValidateEntity(&entity2)
			if len(errs) > 0 {
				t.Errorf("validation errors after round-trip: %+v", errs)
			}
		})
	}
}

func TestLoadInvalidYAML(t *testing.T) {
	tests := []struct {
		name     string
		yamlFile string
		wantCode ErrorCode
	}{
		{
			name:     "missing_id",
			yamlFile: "../../testdata/loreengine/invalid/missing_id.yaml",
			wantCode: ErrIDEmpty,
		},
		{
			name:     "duplicate_fact_ids",
			yamlFile: "../../testdata/loreengine/invalid/duplicate_fact_ids.yaml",
			wantCode: ErrFactIDDuplicate,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := os.ReadFile(tt.yamlFile)
			if err != nil {
				t.Fatalf("failed to read file: %v", err)
			}

			var entity Entity
			if err := yaml.Unmarshal(data, &entity); err != nil {
				t.Fatalf("failed to unmarshal: %v", err)
			}

			errs := ValidateEntity(&entity)
			if len(errs) == 0 {
				t.Fatalf("expected validation errors, got none")
			}

			found := false
			for _, err := range errs {
				if err.Code == tt.wantCode {
					found = true
					break
				}
			}

			if !found {
				t.Errorf("expected error code %s, got errors: %+v", tt.wantCode, errs)
			}
		})
	}
}
