package tts

import (
	"context"
	"testing"

	"npc_service/internal/config"
)

// BenchmarkMockAdapter_Synthesize measures mock adapter overhead
func BenchmarkMockAdapter_Synthesize(b *testing.B) {
	cfg := config.TTSConfig{
		SampleRate: 24000,
	}
	adapter := NewMockAdapter(cfg)
	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := adapter.Synthesize(ctx, "Hello world, this is a test message")
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkMockAdapter_Stream measures streaming overhead
func BenchmarkMockAdapter_Stream(b *testing.B) {
	cfg := config.TTSConfig{
		SampleRate: 24000,
	}
	adapter := NewMockAdapter(cfg)
	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ch, err := adapter.Stream(ctx, "Hello world")
		if err != nil {
			b.Fatal(err)
		}

		// Consume all chunks
		for range ch {
		}
	}
}

// BenchmarkFactory measures factory overhead
func BenchmarkFactory_CreateMockAdapter(b *testing.B) {
	cfg := config.TTSConfig{
		Engine:     "mock",
		SampleRate: 24000,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := NewAdapter(cfg)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkFactory_CreateKokoroAdapter measures Kokoro adapter creation
func BenchmarkFactory_CreateKokoroAdapter(b *testing.B) {
	cfg := config.TTSConfig{
		Engine: "kokoro",
		Kokoro: struct {
			BaseURL  string `mapstructure:"base_url"`
			TimeoutS int    `mapstructure:"timeout_s"`
		}{
			BaseURL:  "http://localhost:8000",
			TimeoutS: 10,
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := NewAdapter(cfg)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkWAVGeneration_100ms measures WAV generation for 100ms audio
func BenchmarkWAVGeneration_100ms(b *testing.B) {
	cfg := config.TTSConfig{
		SampleRate: 24000,
	}
	adapter := NewMockAdapter(cfg)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = adapter.generateWAV(100)
	}
}

// BenchmarkWAVGeneration_1s measures WAV generation for 1 second audio
func BenchmarkWAVGeneration_1s(b *testing.B) {
	cfg := config.TTSConfig{
		SampleRate: 24000,
	}
	adapter := NewMockAdapter(cfg)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = adapter.generateWAV(1000)
	}
}
