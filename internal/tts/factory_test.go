package tts

import (
	"fmt"
	"testing"

	"npc_service/internal/config"
)

func TestNewAdapter_Kokoro(t *testing.T) {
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

	adapter, err := NewAdapter(cfg)
	if err != nil {
		t.Fatalf("NewAdapter(kokoro) error = %v, want nil", err)
	}

	if _, ok := adapter.(*KokoroAdapter); !ok {
		t.Errorf("NewAdapter(kokoro) returned %T, want *KokoroAdapter", adapter)
	}
}

func TestNewAdapter_Mock(t *testing.T) {
	cfg := config.TTSConfig{
		Engine:     "mock",
		SampleRate: 24000,
	}

	adapter, err := NewAdapter(cfg)
	if err != nil {
		t.Fatalf("NewAdapter(mock) error = %v, want nil", err)
	}

	if _, ok := adapter.(*MockAdapter); !ok {
		t.Errorf("NewAdapter(mock) returned %T, want *MockAdapter", adapter)
	}
}

func TestNewAdapter_OpenAI(t *testing.T) {
	cfg := config.TTSConfig{
		Engine: "openai",
		OpenAI: struct {
			Model     string `mapstructure:"model"`
			Voice     string `mapstructure:"voice"`
			APIKeyEnv string `mapstructure:"api_key_env"`
		}{
			Model:     "gpt-4o-mini-tts",
			Voice:     "alloy",
			APIKeyEnv: "OPENAI_API_KEY",
		},
	}

	adapter, err := NewAdapter(cfg)
	if err != nil {
		t.Fatalf("NewAdapter(openai) error = %v, want nil", err)
	}

	if _, ok := adapter.(*OpenAIAdapter); !ok {
		t.Errorf("NewAdapter(openai) returned %T, want *OpenAIAdapter", adapter)
	}
}

func TestNewAdapter_Piper(t *testing.T) {
	cfg := config.TTSConfig{
		Engine: "piper",
	}

	adapter, err := NewAdapter(cfg)
	if err != nil {
		t.Fatalf("NewAdapter(piper) error = %v, want nil", err)
	}

	if _, ok := adapter.(*PiperAdapter); !ok {
		t.Errorf("NewAdapter(piper) returned %T, want *PiperAdapter", adapter)
	}
}

func TestNewAdapter_XTTS(t *testing.T) {
	cfg := config.TTSConfig{
		Engine: "xtts",
	}

	adapter, err := NewAdapter(cfg)
	if err != nil {
		t.Fatalf("NewAdapter(xtts) error = %v, want nil", err)
	}

	if _, ok := adapter.(*XTTSAdapter); !ok {
		t.Errorf("NewAdapter(xtts) returned %T, want *XTTSAdapter", adapter)
	}
}

func TestNewAdapter_Unknown(t *testing.T) {
	cfg := config.TTSConfig{
		Engine: "unknown_engine",
	}

	_, err := NewAdapter(cfg)
	if err == nil {
		t.Error("NewAdapter(unknown_engine) returned nil error, want error")
	}
}

func TestNewAdapter_CaseInsensitive(t *testing.T) {
	tests := []struct {
		engine       string
		expectedType string
	}{
		{"Kokoro", "*tts.KokoroAdapter"},
		{"MOCK", "*tts.MockAdapter"},
		{"OpenAI", "*tts.OpenAIAdapter"},
		{"PiPeR", "*tts.PiperAdapter"},
		{"XtTs", "*tts.XTTSAdapter"},
	}

	for _, tt := range tests {
		t.Run(tt.engine, func(t *testing.T) {
			cfg := config.TTSConfig{
				Engine: tt.engine,
				Kokoro: struct {
					BaseURL  string `mapstructure:"base_url"`
					TimeoutS int    `mapstructure:"timeout_s"`
				}{
					BaseURL:  "http://localhost:8000",
					TimeoutS: 10,
				},
			}

			adapter, err := NewAdapter(cfg)
			if err != nil {
				t.Fatalf("NewAdapter(%s) error = %v, want nil", tt.engine, err)
			}

			adapterType := fmt.Sprintf("%T", adapter)
			if adapterType != tt.expectedType {
				t.Errorf("NewAdapter(%s) returned %s, want %s", tt.engine, adapterType, tt.expectedType)
			}
		})
	}
}

func TestNewAdapter_ConfigPassed(t *testing.T) {
	// Verify that the config is passed to the adapter
	cfg := config.TTSConfig{
		Engine:     "mock",
		SampleRate: 48000, // Non-default value
	}

	adapter, err := NewAdapter(cfg)
	if err != nil {
		t.Fatalf("NewAdapter() error = %v, want nil", err)
	}

	mockAdapter := adapter.(*MockAdapter)
	if mockAdapter.cfg.SampleRate != 48000 {
		t.Errorf("MockAdapter.cfg.SampleRate = %d, want 48000", mockAdapter.cfg.SampleRate)
	}
}
