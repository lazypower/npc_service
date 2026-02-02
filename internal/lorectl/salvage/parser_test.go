package salvage

import (
	"testing"
)

func TestParseClaims_JSON(t *testing.T) {
	input := `[
		{
			"claim_text": "Magic is forbidden within Ornata settlements.",
			"evidence_quote": "No spellwork is permitted within the brass walls.",
			"extract_confidence": "medium",
			"claim_status": "asserted",
			"entities_hint": ["Ornata", "brass walls"],
			"tags": ["law", "magic"]
		}
	]`

	result := ParseClaims(input)

	if len(result.Claims) != 1 {
		t.Fatalf("expected 1 claim, got %d", len(result.Claims))
	}

	if result.ParseQuality != ParseQualityClean {
		t.Errorf("expected clean quality, got %s", result.ParseQuality)
	}

	claim := result.Claims[0]
	if claim.ClaimText != "Magic is forbidden within Ornata settlements." {
		t.Errorf("unexpected claim_text: %s", claim.ClaimText)
	}
	if claim.EvidenceQuote != "No spellwork is permitted within the brass walls." {
		t.Errorf("unexpected evidence_quote: %s", claim.EvidenceQuote)
	}
	if claim.ExtractConfidence != ConfidenceMedium {
		t.Errorf("unexpected confidence: %s", claim.ExtractConfidence)
	}
	if claim.ClaimStatus != StatusAsserted {
		t.Errorf("unexpected status: %s", claim.ClaimStatus)
	}
	if len(claim.EntitiesHint) != 2 {
		t.Errorf("expected 2 entities, got %d", len(claim.EntitiesHint))
	}
}

func TestParseClaims_NDFormat(t *testing.T) {
	input := `CLAIM:
claim_text: Magic is forbidden within Ornata settlements.
evidence_quote: No spellwork is permitted within the brass walls.
extract_confidence: medium
claim_status: asserted
entities_hint: Ornata, brass walls
tags: law, magic

CLAIM:
claim_text: Wind Lies causes rapid-onset hallucinations.
evidence_quote: Inhaled spores cause rapid-onset hallucinations.
extract_confidence: high
claim_status: asserted`

	result := ParseClaims(input)

	if len(result.Claims) != 2 {
		t.Fatalf("expected 2 claims, got %d", len(result.Claims))
	}

	if result.ParseQuality != ParseQualityClean {
		t.Errorf("expected clean quality, got %s", result.ParseQuality)
	}

	claim := result.Claims[0]
	if claim.ClaimText != "Magic is forbidden within Ornata settlements." {
		t.Errorf("unexpected claim_text: %s", claim.ClaimText)
	}
	if len(claim.EntitiesHint) != 2 {
		t.Errorf("expected 2 entities, got %v", claim.EntitiesHint)
	}
}

func TestParseClaims_NDPartialFields(t *testing.T) {
	input := `CLAIM:
claim_text: Magic is forbidden within Ornata settlements.
evidence_quote: No spellwork is permitted within the brass walls.`

	result := ParseClaims(input)

	if len(result.Claims) != 1 {
		t.Fatalf("expected 1 claim, got %d", len(result.Claims))
	}

	// Missing confidence and status means partial quality
	if result.ParseQuality != ParseQualityPartial {
		t.Errorf("expected partial quality, got %s", result.ParseQuality)
	}

	// Should have defaults
	claim := result.Claims[0]
	if claim.ExtractConfidence != ConfidenceMedium {
		t.Errorf("expected default medium confidence, got %s", claim.ExtractConfidence)
	}
	if claim.ClaimStatus != StatusAsserted {
		t.Errorf("expected default asserted status, got %s", claim.ClaimStatus)
	}
}

func TestParseClaims_RegexSalvage(t *testing.T) {
	// Malformed output that should fall through to regex
	input := `Here are the claims:
claim_text: Magic is forbidden within Ornata settlements.
evidence_quote: No spellwork is permitted within the brass walls.`

	result := ParseClaims(input)

	if len(result.Claims) != 1 {
		t.Fatalf("expected 1 claim from salvage, got %d", len(result.Claims))
	}

	if result.ParseQuality != ParseQualityDirty {
		t.Errorf("expected dirty quality, got %s", result.ParseQuality)
	}
}

func TestParseClaims_BulletFormat(t *testing.T) {
	input := `- Magic is forbidden within Ornata | No spellwork is permitted within the brass walls
- Dragons breathe fire that can melt steel | The dragon's fire melted the iron gates`

	result := ParseClaims(input)

	if len(result.Claims) != 2 {
		t.Fatalf("expected 2 claims from bullet format, got %d", len(result.Claims))
	}

	if result.ParseQuality != ParseQualityDirty {
		t.Errorf("expected dirty quality for bullet format, got %s", result.ParseQuality)
	}
}

func TestParseClaims_ValidityThreshold(t *testing.T) {
	input := `[
		{
			"claim_text": "Short",
			"evidence_quote": "Also short"
		},
		{
			"claim_text": "This is a valid claim that is long enough to pass the threshold.",
			"evidence_quote": "This is valid evidence that is also long enough."
		}
	]`

	result := ParseClaims(input)

	// Only the second claim should pass validity threshold
	if len(result.Claims) != 1 {
		t.Fatalf("expected 1 valid claim, got %d", len(result.Claims))
	}

	if result.Claims[0].ClaimText != "This is a valid claim that is long enough to pass the threshold." {
		t.Errorf("wrong claim passed threshold")
	}
}

func TestParseClaims_Empty(t *testing.T) {
	result := ParseClaims("")

	if len(result.Claims) != 0 {
		t.Errorf("expected 0 claims for empty input, got %d", len(result.Claims))
	}

	if len(result.Errors) == 0 {
		t.Error("expected error for empty input")
	}
}

func TestParseRelations_JSON(t *testing.T) {
	input := `{
		"relation_type": "requires",
		"direction": "->",
		"llm_vote": "yes",
		"rationale_short": "Claim A implies Claim B based on the evidence."
	}`

	result := ParseRelations(input)

	if len(result.Relations) != 1 {
		t.Fatalf("expected 1 relation, got %d", len(result.Relations))
	}

	if result.ParseQuality != ParseQualityClean {
		t.Errorf("expected clean quality, got %s", result.ParseQuality)
	}

	rel := result.Relations[0]
	if rel.RelationType != "requires" {
		t.Errorf("unexpected relation_type: %s", rel.RelationType)
	}
	if rel.Direction != DirectionForward {
		t.Errorf("unexpected direction: %s", rel.Direction)
	}
	if rel.LLMVote != VoteYes {
		t.Errorf("unexpected vote: %s", rel.LLMVote)
	}
}

func TestParseRelations_NDFormat(t *testing.T) {
	input := `RELATION:
relation_type: requires
direction: ->
llm_vote: yes
rationale_short: Claim A implies Claim B based on the evidence.`

	result := ParseRelations(input)

	if len(result.Relations) != 1 {
		t.Fatalf("expected 1 relation, got %d", len(result.Relations))
	}

	if result.ParseQuality != ParseQualityClean {
		t.Errorf("expected clean quality, got %s", result.ParseQuality)
	}

	rel := result.Relations[0]
	if rel.RelationType != "requires" {
		t.Errorf("unexpected relation_type: %s", rel.RelationType)
	}
}

func TestParseRelations_NDNoRelation(t *testing.T) {
	input := `RELATION:
relation_type: none
direction: undirected
llm_vote: no
rationale_short: The evidence does not support a clear relationship.`

	result := ParseRelations(input)

	if len(result.Relations) != 1 {
		t.Fatalf("expected 1 relation, got %d", len(result.Relations))
	}

	rel := result.Relations[0]
	if rel.RelationType != "none" {
		t.Errorf("unexpected relation_type: %s", rel.RelationType)
	}
	if rel.IsAccepted() {
		t.Error("'none' relation should not be accepted")
	}
}

func TestParseRelations_RegexSalvage(t *testing.T) {
	input := `Based on my analysis:
relation_type: influences
direction: ->
llm_vote: yes`

	result := ParseRelations(input)

	if len(result.Relations) != 1 {
		t.Fatalf("expected 1 relation from salvage, got %d", len(result.Relations))
	}

	if result.ParseQuality != ParseQualityDirty {
		t.Errorf("expected dirty quality, got %s", result.ParseQuality)
	}
}

func TestClaim_IsValid(t *testing.T) {
	tests := []struct {
		name     string
		claim    Claim
		expected bool
	}{
		{
			name: "valid claim",
			claim: Claim{
				ClaimText:     "This is a valid claim text that is long enough.",
				EvidenceQuote: "This is valid evidence that is also long enough.",
			},
			expected: true,
		},
		{
			name: "short claim_text",
			claim: Claim{
				ClaimText:     "Too short",
				EvidenceQuote: "This is valid evidence that is also long enough.",
			},
			expected: false,
		},
		{
			name: "short evidence",
			claim: Claim{
				ClaimText:     "This is a valid claim text that is long enough.",
				EvidenceQuote: "Too short",
			},
			expected: false,
		},
		{
			name: "exactly 20 chars",
			claim: Claim{
				ClaimText:     "12345678901234567890",
				EvidenceQuote: "12345678901234567890",
			},
			expected: true,
		},
		{
			name: "19 chars",
			claim: Claim{
				ClaimText:     "1234567890123456789",
				EvidenceQuote: "1234567890123456789",
			},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.claim.IsValid() != tt.expected {
				t.Errorf("got %v, want %v", tt.claim.IsValid(), tt.expected)
			}
		})
	}
}

func TestRelationDecision_IsAccepted(t *testing.T) {
	tests := []struct {
		name     string
		relation RelationDecision
		expected bool
	}{
		{
			name: "accepted",
			relation: RelationDecision{
				RelationType: "requires",
				LLMVote:      VoteYes,
			},
			expected: true,
		},
		{
			name: "none type",
			relation: RelationDecision{
				RelationType: "none",
				LLMVote:      VoteYes,
			},
			expected: false,
		},
		{
			name: "vote no",
			relation: RelationDecision{
				RelationType: "requires",
				LLMVote:      VoteNo,
			},
			expected: false,
		},
		{
			name: "vote uncertain",
			relation: RelationDecision{
				RelationType: "requires",
				LLMVote:      VoteUncertain,
			},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.relation.IsAccepted() != tt.expected {
				t.Errorf("got %v, want %v", tt.relation.IsAccepted(), tt.expected)
			}
		})
	}
}

func TestContainsJSON(t *testing.T) {
	tests := []struct {
		input    string
		expected bool
	}{
		{`[{"key": "value"}]`, true},
		{`{"key": "value"}`, true},
		{`  [{"key": "value"}]`, true},
		{`CLAIM:\nclaim_text: test`, false},
		{`plain text`, false},
	}

	for _, tt := range tests {
		if ContainsJSON(tt.input) != tt.expected {
			t.Errorf("ContainsJSON(%q) = %v, want %v", tt.input, ContainsJSON(tt.input), tt.expected)
		}
	}
}

func TestContainsNDClaims(t *testing.T) {
	tests := []struct {
		input    string
		expected bool
	}{
		{"CLAIM:\nclaim_text: test", true},
		{"Some preamble\nCLAIM:\nclaim_text: test", true},
		{"claim:\nclaim_text: test", true}, // case insensitive
		{`[{"claim_text": "test"}]`, false},
		{"plain text", false},
	}

	for _, tt := range tests {
		if ContainsNDClaims(tt.input) != tt.expected {
			t.Errorf("ContainsNDClaims(%q) = %v, want %v", tt.input, ContainsNDClaims(tt.input), tt.expected)
		}
	}
}

func TestContainsNDRelations(t *testing.T) {
	tests := []struct {
		input    string
		expected bool
	}{
		{"RELATION:\nrelation_type: requires", true},
		{"Some preamble\nRELATION:\nrelation_type: none", true},
		{"relation:\nrelation_type: test", true}, // case insensitive
		{`{"relation_type": "test"}`, false},
		{"plain text", false},
	}

	for _, tt := range tests {
		if ContainsNDRelations(tt.input) != tt.expected {
			t.Errorf("ContainsNDRelations(%q) = %v, want %v", tt.input, ContainsNDRelations(tt.input), tt.expected)
		}
	}
}

func TestParseCommaSeparated(t *testing.T) {
	tests := []struct {
		input    string
		expected []string
	}{
		{"a, b, c", []string{"a", "b", "c"}},
		{"single", []string{"single"}},
		{"  spaces  ,  around  ", []string{"spaces", "around"}},
		{"", nil},
		{",,,", nil},
	}

	for _, tt := range tests {
		result := parseCommaSeparated(tt.input)
		if len(result) != len(tt.expected) {
			t.Errorf("parseCommaSeparated(%q) = %v, want %v", tt.input, result, tt.expected)
			continue
		}
		for i := range result {
			if result[i] != tt.expected[i] {
				t.Errorf("parseCommaSeparated(%q)[%d] = %q, want %q", tt.input, i, result[i], tt.expected[i])
			}
		}
	}
}

// Benchmark parsing
func BenchmarkParseClaims_JSON(b *testing.B) {
	input := `[{"claim_text": "This is a valid claim text that is long enough.", "evidence_quote": "This is valid evidence that is also long enough.", "extract_confidence": "high", "claim_status": "asserted"}]`

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ParseClaims(input)
	}
}

func BenchmarkParseClaims_ND(b *testing.B) {
	input := `CLAIM:
claim_text: This is a valid claim text that is long enough.
evidence_quote: This is valid evidence that is also long enough.
extract_confidence: high
claim_status: asserted`

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ParseClaims(input)
	}
}
