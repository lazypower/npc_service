package models

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSchemaVersionConstant(t *testing.T) {
	if SchemaVersion != "0.4.1" {
		t.Fatalf("expected schema version 0.4.1, got %s", SchemaVersion)
	}
}

func TestClaimsArrayJSONTags(t *testing.T) {
	claims := ClaimsArray{
		SchemaVersion: SchemaVersion,
		Claims: []Claim{{
			ClaimID:      "aabbccddeeff0011",
			ChunkID:      "0123456789abcdef",
			ClaimText:    "Test claim",
			Evidence:     "Test evidence",
			FullSentence: "Test evidence.",
		}},
	}

	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal claims array: %v", err)
	}
	jsonStr := string(payload)

	checks := []string{"\"schema_version\"", "\"claims\"", "\"claim_id\"", "\"claim_text\""}
	for _, check := range checks {
		if !strings.Contains(jsonStr, check) {
			t.Fatalf("expected json to contain %s", check)
		}
	}
}

func TestRelationsArrayJSONTags(t *testing.T) {
	relations := RelationsArray{
		SchemaVersion: SchemaVersion,
		Relations: []Relation{{
			RelationID: "abcdef0123456789_0000",
			ChunkID:    "0123456789abcdef",
			ClaimID:    "aabbccddeeff0011",
			Subject:    "Sky",
			Verb:       "is",
			Object:     "blue",
			Evidence:   "Sky is blue",
		}},
	}

	payload, err := json.Marshal(relations)
	if err != nil {
		t.Fatalf("marshal relations array: %v", err)
	}
	jsonStr := string(payload)

	checks := []string{"\"schema_version\"", "\"relations\"", "\"relation_id\"", "\"relation\""}
	for _, check := range checks {
		if !strings.Contains(jsonStr, check) {
			t.Fatalf("expected json to contain %s", check)
		}
	}
}

func TestManifestStructuresExcludeContent(t *testing.T) {
	docChunks := DocumentChunks{
		SchemaVersion: SchemaVersion,
		Document:      "doc.md",
		Chunks: []ChunkManifestEntry{{
			ChunkID:      "0123456789abcdef",
			OffsetBytes:  0,
			OffsetTokens: 0,
			LengthTokens: 10,
		}},
	}

	payload, err := json.Marshal(docChunks)
	if err != nil {
		t.Fatalf("marshal document chunks: %v", err)
	}
	jsonStr := string(payload)

	for _, forbidden := range []string{"\"content\"", "\"claim_text\"", "\"evidence\""} {
		if strings.Contains(jsonStr, forbidden) {
			t.Fatalf("manifest should not contain %s", forbidden)
		}
	}
}

func TestClaimManifestEntryFields(t *testing.T) {
	manifest := DocumentClaims{
		SchemaVersion: SchemaVersion,
		Document:      "doc.md",
		Claims: []ClaimManifestEntry{{
			ClaimID: "aabbccddeeff0011",
			ChunkID: "0123456789abcdef",
		}},
	}

	payload, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("marshal claim manifest: %v", err)
	}
	jsonStr := string(payload)

	if strings.Contains(jsonStr, "claim_text") || strings.Contains(jsonStr, "evidence") {
		t.Fatalf("claim manifest should not include claim text or evidence")
	}
}

func TestRelationManifestEntryFields(t *testing.T) {
	manifest := DocumentRelations{
		SchemaVersion: SchemaVersion,
		Document:      "doc.md",
		Relations: []RelationManifestEntry{{
			RelationID: "abcdef0123456789_0000",
			ChunkID:    "0123456789abcdef",
			ClaimID:    "aabbccddeeff0011",
		}},
	}

	payload, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("marshal relation manifest: %v", err)
	}
	jsonStr := string(payload)

	if strings.Contains(jsonStr, "subject") || strings.Contains(jsonStr, "object") {
		t.Fatalf("relation manifest should not include subject or object")
	}
}
