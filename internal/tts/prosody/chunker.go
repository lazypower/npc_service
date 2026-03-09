package prosody

import (
	"strings"
)

const (
	breathGroupMin = 5
	breathGroupMax = 14
)

var breathConjunctions = []string{
	" but ", " and ", " or ", " yet ", " so ",
	" because ", " although ", " while ", " which ", " where ",
	" when ", " since ", " though ", " unless ", " that ",
}

// ChunkText splits text into sentences and then into breath groups.
func ChunkText(text string) []string {
	sentences := SplitSentences(text)
	var chunks []string
	for _, s := range sentences {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		chunks = append(chunks, SplitBreathGroups(s)...)
	}
	return chunks
}

// SplitSentences breaks text into sentences, preserving pacing markers as standalone elements.
func SplitSentences(text string) []string {
	var sentences []string
	var current strings.Builder

	lines := strings.Split(text, "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "(long-break)" || trimmed == "(breath)" {
			if current.Len() > 0 {
				sentences = append(sentences, splitBySentenceEndings(current.String())...)
				current.Reset()
			}
			sentences = append(sentences, trimmed)
			continue
		}
		if current.Len() > 0 {
			current.WriteString(" ")
		}
		current.WriteString(trimmed)
	}

	if current.Len() > 0 {
		sentences = append(sentences, splitBySentenceEndings(current.String())...)
	}

	return sentences
}

// SplitBreathGroups breaks a sentence into breath-sized chunks (5-14 words).
func SplitBreathGroups(sentence string) []string {
	words := strings.Fields(stripMarkers(sentence))
	if len(words) <= breathGroupMax {
		return []string{sentence}
	}

	if groups := splitAtCommas(sentence); groups != nil {
		return groups
	}

	if groups := splitAtConjunctions(sentence); groups != nil {
		return groups
	}

	return []string{sentence}
}

func splitBySentenceEndings(text string) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}

	var sentences []string
	var current strings.Builder

	runes := []rune(text)
	for i, r := range runes {
		current.WriteRune(r)

		if r == '.' || r == '!' || r == '?' {
			if r == '.' {
				if i+1 < len(runes) && runes[i+1] == '.' {
					continue
				}
				if i > 0 && runes[i-1] == '.' {
					if i+1 >= len(runes) || runes[i+1] == ' ' {
						s := strings.TrimSpace(current.String())
						if s != "" {
							sentences = append(sentences, s)
						}
						current.Reset()
					}
					continue
				}
			}
			if i+1 >= len(runes) || runes[i+1] == ' ' {
				s := strings.TrimSpace(current.String())
				if s != "" {
					sentences = append(sentences, s)
				}
				current.Reset()
			}
		}
	}

	if current.Len() > 0 {
		s := strings.TrimSpace(current.String())
		if s != "" {
			sentences = append(sentences, s)
		}
	}

	return sentences
}

func splitAtCommas(sentence string) []string {
	parts := splitPreservingMarkers(sentence, ",")
	if len(parts) < 2 {
		return nil
	}

	var groups []string
	var current strings.Builder
	currentWords := 0

	for i, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		partWords := len(strings.Fields(stripMarkers(part)))

		if currentWords > 0 && currentWords+partWords > breathGroupMax && currentWords >= breathGroupMin {
			groups = append(groups, strings.TrimSpace(current.String()))
			current.Reset()
			currentWords = 0
		}

		if current.Len() > 0 {
			current.WriteString(", ")
		}
		current.WriteString(part)
		currentWords += partWords

		_ = i
	}

	if current.Len() > 0 {
		remainder := strings.TrimSpace(current.String())
		if len(groups) > 0 && currentWords < breathGroupMin {
			groups[len(groups)-1] += ", " + remainder
		} else {
			groups = append(groups, remainder)
		}
	}

	if len(groups) < 2 {
		return nil
	}
	return groups
}

func splitAtConjunctions(sentence string) []string {
	lowerSentence := strings.ToLower(sentence)

	type splitCandidate struct {
		pos     int
		conjLen int
	}

	sentenceLen := len(sentence)
	mid := sentenceLen / 2
	var best *splitCandidate

	for _, conj := range breathConjunctions {
		idx := strings.Index(lowerSentence, conj)
		for idx >= 0 {
			beforeWords := len(strings.Fields(stripMarkers(sentence[:idx])))
			afterWords := len(strings.Fields(stripMarkers(sentence[idx+len(conj):])))

			if beforeWords >= breathGroupMin && afterWords >= breathGroupMin {
				if best == nil || abs(idx-mid) < abs(best.pos-mid) {
					best = &splitCandidate{pos: idx, conjLen: len(conj)}
				}
			}

			next := strings.Index(lowerSentence[idx+len(conj):], conj)
			if next < 0 {
				break
			}
			idx = idx + len(conj) + next
		}
	}

	if best == nil {
		return nil
	}

	first := strings.TrimSpace(sentence[:best.pos])
	second := strings.TrimSpace(sentence[best.pos+1:])

	var result []string
	result = append(result, SplitBreathGroups(first)...)
	result = append(result, SplitBreathGroups(second)...)
	return result
}

func splitPreservingMarkers(text, delim string) []string {
	var parts []string
	var current strings.Builder
	depth := 0

	for i := 0; i < len(text); i++ {
		if text[i] == '(' {
			depth++
		} else if text[i] == ')' && depth > 0 {
			depth--
		}

		if depth == 0 && i+len(delim) <= len(text) && text[i:i+len(delim)] == delim {
			parts = append(parts, current.String())
			current.Reset()
			i += len(delim) - 1
			continue
		}
		current.WriteByte(text[i])
	}

	if current.Len() > 0 {
		parts = append(parts, current.String())
	}
	return parts
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
