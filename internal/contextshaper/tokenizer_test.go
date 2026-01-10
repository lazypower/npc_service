package contextshaper

import "testing"

func TestSimpleTokenizer_EstimateTokens(t *testing.T) {
	tokenizer := &SimpleTokenizer{}

	tests := []struct {
		name string
		text string
		want int
	}{
		{
			name: "empty string",
			text: "",
			want: 0,
		},
		{
			name: "single word",
			text: "Hello",
			want: 2, // 1 word * 1.1 = 1.1 ~= 2 (rounded up)
		},
		{
			name: "multiple words",
			text: "Hello there friend",
			want: 4, // 3 words * 1.1 = 3.3 ~= 4
		},
		{
			name: "sentence with punctuation",
			text: "You are a helpful NPC!",
			want: 6, // 5 words * 1.1 = 5.5 ~= 6
		},
		{
			name: "multiline text",
			text: "First line\nSecond line\nThird line",
			want: 7, // 6 words * 1.1 = 6.6 ~= 7
		},
		{
			name: "text with extra whitespace",
			text: "   Hello    world   ",
			want: 3, // 2 words * 1.1 = 2.2 ~= 3
		},
		{
			name: "10 words (buffer test)",
			text: "one two three four five six seven eight nine ten",
			want: 11, // 10 words * 1.1 = 11
		},
		{
			name: "100 words (safety buffer verification)",
			text: "word " + // repeat "word " 99 more times
				"word word word word word word word word word word " +
				"word word word word word word word word word word " +
				"word word word word word word word word word word " +
				"word word word word word word word word word word " +
				"word word word word word word word word word word " +
				"word word word word word word word word word word " +
				"word word word word word word word word word word " +
				"word word word word word word word word word word " +
				"word word word word word word word word word word " +
				"word word word word word word word word word",
			want: 110, // 100 words * 1.1 = 110
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tokenizer.EstimateTokens(tt.text)
			if got != tt.want {
				t.Errorf("EstimateTokens(%q) = %d, want %d", tt.text, got, tt.want)
			}
		})
	}
}

func TestSimpleTokenizer_SafetyBuffer(t *testing.T) {
	tokenizer := &SimpleTokenizer{}

	// Verify that the tokenizer ALWAYS overestimates (or equals)
	// the raw word count, providing a conservative estimate
	testCases := []int{1, 5, 10, 50, 100, 500}

	for _, wordCount := range testCases {
		// Build text with exact word count
		text := ""
		for i := 0; i < wordCount; i++ {
			if i > 0 {
				text += " "
			}
			text += "word"
		}

		tokens := tokenizer.EstimateTokens(text)

		// Should always be >= word count
		if tokens < wordCount {
			t.Errorf("EstimateTokens for %d words = %d (UNDERESTIMATE! Should be >= %d)",
				wordCount, tokens, wordCount)
		}

		// Should be exactly 10% buffer (rounded up)
		expectedMin := (wordCount * 11 + 9) / 10
		if tokens != expectedMin {
			t.Errorf("EstimateTokens for %d words = %d, want %d (10%% buffer)",
				wordCount, tokens, expectedMin)
		}
	}
}
