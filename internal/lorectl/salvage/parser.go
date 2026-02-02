package salvage

// Parser orchestrates the multi-format parsing strategy.
//
// Parse order (per spec §4.1):
//   1. Attempt JSON parse (array of objects with required fields)
//   2. If JSON fails, parse ND-Claims/ND-Relations blocks
//   3. If ND parse fails or is partial, fall back to regex salvage
//
// The parser produces internal Claim/RelationDecision structures with ParseQuality.
// Never retry because of format or schema drift.

// ParseClaims attempts to parse claims from LLM output using the dual-format contract.
// Returns the best result available, with quality indicator.
func ParseClaims(rawOutput string) ClaimParseResult {
	result := ClaimParseResult{
		RawOutput:    rawOutput,
		ParseQuality: ParseQualityDirty,
	}

	if rawOutput == "" {
		result.Errors = append(result.Errors, "empty output")
		return result
	}

	// Strategy 1: Try JSON first (if it looks like JSON)
	if ContainsJSON(rawOutput) {
		claims, errors := ParseJSONClaims(rawOutput)
		if len(claims) > 0 {
			validClaims := filterValidClaims(claims)
			if len(validClaims) > 0 {
				result.Claims = validClaims
				result.ParseQuality = determineClaimsQuality(validClaims)
				result.Errors = errors
				return result
			}
		}
		result.Errors = append(result.Errors, errors...)
	}

	// Strategy 2: Try ND-Claims format
	if ContainsNDClaims(rawOutput) {
		claims, errors := ParseNDClaims(rawOutput)
		if len(claims) > 0 {
			validClaims := filterValidClaims(claims)
			if len(validClaims) > 0 {
				result.Claims = validClaims
				result.ParseQuality = determineClaimsQuality(validClaims)
				result.Errors = errors
				return result
			}
		}
		result.Errors = append(result.Errors, errors...)
	}

	// Strategy 3: Regex salvage (last resort)
	claims, errors := RegexSalvageClaims(rawOutput)
	validClaims := filterValidClaims(claims)
	if len(validClaims) > 0 {
		result.Claims = validClaims
		result.ParseQuality = ParseQualityDirty
	}
	result.Errors = append(result.Errors, errors...)

	return result
}

// ParseRelations attempts to parse relation decisions from LLM output.
// Returns the best result available, with quality indicator.
func ParseRelations(rawOutput string) RelationParseResult {
	result := RelationParseResult{
		RawOutput:    rawOutput,
		ParseQuality: ParseQualityDirty,
	}

	if rawOutput == "" {
		result.Errors = append(result.Errors, "empty output")
		return result
	}

	// Strategy 1: Try JSON first (if it looks like JSON)
	if ContainsJSON(rawOutput) {
		relations, errors := ParseJSONRelations(rawOutput)
		if len(relations) > 0 {
			result.Relations = relations
			result.ParseQuality = determineRelationsQuality(relations)
			result.Errors = errors
			return result
		}
		result.Errors = append(result.Errors, errors...)
	}

	// Strategy 2: Try ND-Relations format
	if ContainsNDRelations(rawOutput) {
		relations, errors := ParseNDRelations(rawOutput)
		if len(relations) > 0 {
			result.Relations = relations
			result.ParseQuality = determineRelationsQuality(relations)
			result.Errors = errors
			return result
		}
		result.Errors = append(result.Errors, errors...)
	}

	// Strategy 3: Regex salvage (last resort)
	relations, errors := RegexSalvageRelations(rawOutput)
	if len(relations) > 0 {
		result.Relations = relations
		result.ParseQuality = ParseQualityDirty
	}
	result.Errors = append(result.Errors, errors...)

	return result
}

// filterValidClaims returns only claims that meet the validity threshold.
// Per spec §4.2: claim_text >= 20 chars AND evidence_quote >= 20 chars.
func filterValidClaims(claims []Claim) []Claim {
	valid := make([]Claim, 0, len(claims))
	for _, c := range claims {
		if c.IsValid() {
			valid = append(valid, c)
		}
	}
	return valid
}

// determineClaimsQuality determines overall quality based on individual claim qualities.
func determineClaimsQuality(claims []Claim) ParseQuality {
	if len(claims) == 0 {
		return ParseQualityDirty
	}

	allClean := true
	anyDirty := false

	for _, c := range claims {
		if c.ParseQuality != ParseQualityClean {
			allClean = false
		}
		if c.ParseQuality == ParseQualityDirty {
			anyDirty = true
		}
	}

	if allClean {
		return ParseQualityClean
	}
	if anyDirty {
		return ParseQualityDirty
	}
	return ParseQualityPartial
}

// determineRelationsQuality determines overall quality based on individual relation qualities.
func determineRelationsQuality(relations []RelationDecision) ParseQuality {
	if len(relations) == 0 {
		return ParseQualityDirty
	}

	allClean := true
	anyDirty := false

	for _, r := range relations {
		if r.ParseQuality != ParseQualityClean {
			allClean = false
		}
		if r.ParseQuality == ParseQualityDirty {
			anyDirty = true
		}
	}

	if allClean {
		return ParseQualityClean
	}
	if anyDirty {
		return ParseQualityDirty
	}
	return ParseQualityPartial
}

// ParseClaimsOrEmpty parses claims, returning empty result on total failure (no error).
// This is the tolerant interface that never returns an error - per spec, no retries on format drift.
func ParseClaimsOrEmpty(rawOutput string) ClaimParseResult {
	return ParseClaims(rawOutput)
}

// ParseRelationsOrEmpty parses relations, returning empty result on total failure (no error).
// This is the tolerant interface that never returns an error - per spec, no retries on format drift.
func ParseRelationsOrEmpty(rawOutput string) RelationParseResult {
	return ParseRelations(rawOutput)
}
