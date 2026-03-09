package prosody

import (
	"strings"
	"testing"
)

func TestAnnotateSentences_CompanionLane(t *testing.T) {
	input := "I've been thinking about that. What if we tried something different? That would be amazing! Sometimes you just need to sit with it."
	got := AnnotateSentences(input, "companion")

	if len(got) != 4 {
		t.Fatalf("expected 4 sentences, got %d: %v", len(got), got)
	}

	if !strings.HasPrefix(got[0], "(calm)") {
		t.Errorf("sentence 0: expected (calm) prefix, got %q", got[0])
	}
	if !strings.HasPrefix(got[1], "(curious)") {
		t.Errorf("sentence 1: expected (curious) prefix, got %q", got[1])
	}
	if !strings.HasPrefix(got[2], "(excited)") {
		t.Errorf("sentence 2: expected (excited) prefix, got %q", got[2])
	}
	if !strings.HasPrefix(got[3], "(calm)") {
		t.Errorf("sentence 3: expected (calm) prefix, got %q", got[3])
	}
}

func TestAnnotateText_CompanionLane_SpaceJoined(t *testing.T) {
	input := "Hello. How are you?"
	got := AnnotateText(input, "companion")
	if strings.Contains(got, "\n") {
		t.Errorf("AnnotateText should not contain newlines, got %q", got)
	}
}

func TestAnnotateSentences_IntimateLane(t *testing.T) {
	input := "I've been thinking about that. What if we tried something different?"
	got := AnnotateSentences(input, "intimate")

	if len(got) != 2 {
		t.Fatalf("expected 2 sentences, got %d: %v", len(got), got)
	}

	if !strings.HasPrefix(got[0], "(soft tone)") {
		t.Errorf("sentence 0: expected (soft tone) prefix, got %q", got[0])
	}
	if !strings.HasPrefix(got[1], "(uncertain)") {
		t.Errorf("sentence 1: expected (uncertain) prefix, got %q", got[1])
	}
}

func TestAnnotateText_EmptyLane(t *testing.T) {
	input := "Hello there."
	got := AnnotateText(input, "")
	if got != input {
		t.Errorf("empty lane should return input unchanged, got %q", got)
	}
}

func TestAnnotateText_UnknownLane(t *testing.T) {
	input := "Hello there."
	got := AnnotateText(input, "nonexistent")
	if got != input {
		t.Errorf("unknown lane should return input unchanged, got %q", got)
	}
}

func TestSubstituteEffects_Laughing(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"That's so funny hahaha", "That's so funny (laughing)"},
		{"Oh haha, classic", "Oh (chuckling), classic"},
		{"lmao that's great", "(laughing) that's great"},
		{"heh, nice", "(chuckling), nice"},
		{"lol what", "(chuckling) what"},
	}
	for _, tt := range tests {
		got := SubstituteEffects(tt.input)
		if got != tt.want {
			t.Errorf("SubstituteEffects(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestSubstituteEffects_AsteriskCues(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"I can't *sigh*", "I can't (sighing)"},
		{"*sighs* whatever", "(sighing) whatever"},
		{"Wait *gasp* you didn't!", "Wait (gasping) you didn't!"},
		{"*crying* It's over", "(crying loudly) It's over"},
		{"*sobs* I can't", "(sobbing) I can't"},
		{"*groan* not again", "(groaning) not again"},
		{"so tired *yawns*", "so tired (yawning)"},
	}
	for _, tt := range tests {
		got := SubstituteEffects(tt.input)
		if got != tt.want {
			t.Errorf("SubstituteEffects(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestSubstituteEffects_Groaning(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"Ugh, not again", "(groaning), not again"},
		{"ughhh really", "(groaning) really"},
	}
	for _, tt := range tests {
		got := SubstituteEffects(tt.input)
		if got != tt.want {
			t.Errorf("SubstituteEffects(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestInsertPacing_EmDash(t *testing.T) {
	input := "I thought — maybe not"
	got := InsertPacing(input)
	if !strings.Contains(got, "(break)") {
		t.Errorf("expected (break) for em dash, got %q", got)
	}
	if strings.Contains(got, "—") {
		t.Errorf("em dash should be replaced, got %q", got)
	}
}

func TestInsertPacing_Semicolon(t *testing.T) {
	input := "It works; barely"
	got := InsertPacing(input)
	if !strings.Contains(got, "(break)") {
		t.Errorf("expected (break) for semicolon, got %q", got)
	}
}

func TestInsertPacing_ParagraphBreak(t *testing.T) {
	input := "First paragraph.\n\nSecond paragraph."
	got := InsertPacing(input)
	if !strings.Contains(got, "(breath)") {
		t.Errorf("expected (breath) for paragraph break, got %q", got)
	}
}

func TestInsertPacing_SentenceFinalEllipsis(t *testing.T) {
	input := "And then it was over..."
	got := InsertPacing(input)
	if !strings.Contains(got, "(long-break)") {
		t.Errorf("expected (long-break) for sentence-final ellipsis, got %q", got)
	}
}

func TestAnnotateText_FullPipeline(t *testing.T) {
	input := "Oh haha, you said that? That's hilarious hahaha! I can't even... *sighs* You're impossible."
	got := AnnotateText(input, "playful")

	if !strings.Contains(got, "(chuckling)") {
		t.Errorf("expected (chuckling), got %q", got)
	}
	if !strings.Contains(got, "(laughing)") {
		t.Errorf("expected (laughing), got %q", got)
	}
	if !strings.Contains(got, "(sighing)") {
		t.Errorf("expected (sighing), got %q", got)
	}

	if !strings.Contains(got, "(curious)") && !strings.Contains(got, "(surprised)") {
		t.Errorf("expected question marker from playful palette, got %q", got)
	}

	if strings.Contains(got, "\n") {
		t.Errorf("should not contain newlines, got %q", got)
	}
}

func TestAnnotateText_ParagraphBreakFolded(t *testing.T) {
	input := "First thought.\n\nSecond thought."
	got := AnnotateSentences(input, "reflective")

	if len(got) != 2 {
		t.Fatalf("expected 2 sentences, got %d: %v", len(got), got)
	}
	if !strings.Contains(got[0], "(breath)") {
		t.Errorf("expected (breath) folded into first sentence, got %v", got)
	}
}

func TestCleanForSpeech(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"numbered list", "1. First\n2. Second", "First\nSecond"},
		{"bullets", "- one\n- two", "one\ntwo"},
		{"horizontal rule", "text\n---\nmore", "text\n\nmore"},
		{"tabs to spaces", "hello\tworld", "hello world"},
		{"emoji stripped", "Hello 😊 world", "Hello world"},
		{"unicode dash stripped", "text\n⸻\nmore", "text\n\nmore"},
		{"accented chars stripped", "café résumé", "caf rsum"},
	}
	for _, tt := range tests {
		got := CleanForSpeech(tt.input)
		if strings.TrimSpace(got) != strings.TrimSpace(tt.want) {
			t.Errorf("%s: CleanForSpeech(%q) = %q, want %q", tt.name, tt.input, got, tt.want)
		}
	}
}

func TestSplitBreathGroups_Short(t *testing.T) {
	input := "This is a short sentence."
	got := SplitBreathGroups(input)
	if len(got) != 1 || got[0] != input {
		t.Errorf("short sentence should pass through, got %v", got)
	}
}

func TestSplitBreathGroups_LongWithCommas(t *testing.T) {
	input := "This density is actually where graphification starts paying off, because once you have entity normalization and relation deduplication, the graph becomes far more useful than prose ever was."
	got := SplitBreathGroups(input)
	if len(got) < 2 {
		t.Errorf("expected breath group split, got %d groups: %v", len(got), got)
	}
	for i, g := range got {
		words := len(strings.Fields(g))
		if words > 20 {
			t.Errorf("group %d too long (%d words): %q", i, words, g)
		}
	}
}

func TestSplitBreathGroups_LongWithConjunction(t *testing.T) {
	input := "The model holds a conversational stance longer before collapsing into mirroring because the parameter count gives it more capacity for behavioral coherence."
	got := SplitBreathGroups(input)
	if len(got) < 2 {
		t.Errorf("expected conjunction split, got %d groups: %v", len(got), got)
	}
}

func TestSplitBreathGroups_PreservesMarkers(t *testing.T) {
	input := "(laughing) That was hilarious, I can't believe you actually said that to the whole team, they were completely stunned."
	got := SplitBreathGroups(input)
	for _, g := range got {
		if strings.Contains(g, "(laughing") && !strings.Contains(g, "(laughing)") {
			t.Errorf("marker was split: %q", g)
		}
	}
}

func TestSplitBreathGroups_AtExactBoundary(t *testing.T) {
	input := "One two three four five six seven eight nine ten eleven twelve thirteen fourteen."
	got := SplitBreathGroups(input)
	if len(got) != 1 {
		t.Errorf("14 words should not split, got %d groups: %v", len(got), got)
	}
}

func TestBreathGroups_RealWorldDense(t *testing.T) {
	input := `Yeah that's properly dense, not just a lot of nouns.

What Claude is describing is the difference between a setting with many entities and a setting with high relational load. Your corpus is clearly the second.

Thirty docs turning into 505 claims and 570 relations and 50 entities in the first classification batch alone means the setting has a high edge-to-node ratio. That's the real tell.

You don't just have places, factions, events, and people. You have them all mutually constraining each other through trade, geography, theology, conflict, history, and movement through the region. That's why it feels webby instead of list-like.`

	got := AnnotateSentences(input, "companion")
	for i, g := range got {
		words := len(strings.Fields(g))
		t.Logf("  chunk %d (%2d words): %s", i+1, words, g)
	}
	t.Logf("  total chunks: %d", len(got))

	for i, g := range got {
		words := len(strings.Fields(g))
		if words > 22 {
			t.Errorf("chunk %d too long (%d words): %q", i+1, words, g)
		}
	}
}

func TestSplitSentences(t *testing.T) {
	tests := []struct {
		input string
		want  int
	}{
		{"Hello.", 1},
		{"Hello. World.", 2},
		{"What? Really! Yes.", 3},
		{"Wait... no.", 2},
		{"", 0},
	}
	for _, tt := range tests {
		got := splitBySentenceEndings(tt.input)
		if len(got) != tt.want {
			t.Errorf("splitBySentenceEndings(%q) = %d sentences %v, want %d", tt.input, len(got), got, tt.want)
		}
	}
}
