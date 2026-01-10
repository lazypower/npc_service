package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad_ValidConfig(t *testing.T) {
	configPath := "../../testdata/test_router.yaml"

	cfg, err := Load(configPath)
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}

	// Verify server config
	if cfg.Server.Port != 9090 {
		t.Errorf("Server.Port = %d, want 9090", cfg.Server.Port)
	}

	if cfg.Server.ReadTimeoutMs != 6000 {
		t.Errorf("Server.ReadTimeoutMs = %d, want 6000", cfg.Server.ReadTimeoutMs)
	}

	if cfg.Server.WriteTimeoutMs != 12000 {
		t.Errorf("Server.WriteTimeoutMs = %d, want 12000", cfg.Server.WriteTimeoutMs)
	}

	// Verify LLM config (new Ollama-based config)
	if cfg.LLM.OllamaEndpoint != "http://test-ollama:11434" {
		t.Errorf("LLM.OllamaEndpoint = %q, want %q", cfg.LLM.OllamaEndpoint, "http://test-ollama:11434")
	}

	if cfg.LLM.QueueSize != 15 {
		t.Errorf("LLM.QueueSize = %d, want 15", cfg.LLM.QueueSize)
	}

	if cfg.LLM.TimeoutMs != 25000 {
		t.Errorf("LLM.TimeoutMs = %d, want 25000", cfg.LLM.TimeoutMs)
	}

	// Verify TTS config (Phase 8)
	if cfg.TTS.Enabled != false {
		t.Errorf("TTS.Enabled = %v, want false", cfg.TTS.Enabled)
	}

	if cfg.TTS.Engine != "mock" {
		t.Errorf("TTS.Engine = %q, want %q", cfg.TTS.Engine, "mock")
	}

	if cfg.TTS.OutputFormat != "wav" {
		t.Errorf("TTS.OutputFormat = %q, want %q", cfg.TTS.OutputFormat, "wav")
	}

	if cfg.TTS.Voice != "test_voice" {
		t.Errorf("TTS.Voice = %q, want %q", cfg.TTS.Voice, "test_voice")
	}

	if cfg.TTS.SampleRate != 24000 {
		t.Errorf("TTS.SampleRate = %d, want 24000", cfg.TTS.SampleRate)
	}

	if cfg.TTS.Kokoro.BaseURL != "http://test-kokoro:8000" {
		t.Errorf("TTS.Kokoro.BaseURL = %q, want %q", cfg.TTS.Kokoro.BaseURL, "http://test-kokoro:8000")
	}

	if cfg.TTS.Kokoro.TimeoutS != 5 {
		t.Errorf("TTS.Kokoro.TimeoutS = %d, want 5", cfg.TTS.Kokoro.TimeoutS)
	}

	if cfg.TTS.OpenAI.Model != "gpt-4o-mini-tts" {
		t.Errorf("TTS.OpenAI.Model = %q, want %q", cfg.TTS.OpenAI.Model, "gpt-4o-mini-tts")
	}

	if cfg.TTS.OpenAI.Voice != "alloy" {
		t.Errorf("TTS.OpenAI.Voice = %q, want %q", cfg.TTS.OpenAI.Voice, "alloy")
	}

	if cfg.TTS.OpenAI.APIKeyEnv != "TEST_OPENAI_KEY" {
		t.Errorf("TTS.OpenAI.APIKeyEnv = %q, want %q", cfg.TTS.OpenAI.APIKeyEnv, "TEST_OPENAI_KEY")
	}

	// Verify Context config
	if cfg.Context.IdleTimeoutSec != 180 {
		t.Errorf("Context.IdleTimeoutSec = %d, want 180", cfg.Context.IdleTimeoutSec)
	}

	if cfg.Context.CleanupIntervalSec != 45 {
		t.Errorf("Context.CleanupIntervalSec = %d, want 45", cfg.Context.CleanupIntervalSec)
	}

	if cfg.Context.MaxSessions != 1024 {
		t.Errorf("Context.MaxSessions = %d, want 1024", cfg.Context.MaxSessions)
	}

	// Verify Phase 7 context shaping config
	if cfg.Context.RawTurns != 4 {
		t.Errorf("Context.RawTurns = %d, want 4", cfg.Context.RawTurns)
	}

	if cfg.Context.MaxContextTokens != 2048 {
		t.Errorf("Context.MaxContextTokens = %d, want 2048", cfg.Context.MaxContextTokens)
	}

	if cfg.Context.SummaryTargetTokens != 256 {
		t.Errorf("Context.SummaryTargetTokens = %d, want 256", cfg.Context.SummaryTargetTokens)
	}
}

func TestLoad_NonExistentFile(t *testing.T) {
	_, err := Load("/nonexistent/path/router.yaml")
	if err == nil {
		t.Error("Load() with nonexistent file returned nil error, want error")
	}
}

func TestLoad_InvalidYAML(t *testing.T) {
	tmpFile := filepath.Join(t.TempDir(), "invalid.yaml")

	invalidYAML := `
server:
  port: "not a number"
  invalid: [unclosed
`

	if err := os.WriteFile(tmpFile, []byte(invalidYAML), 0644); err != nil {
		t.Fatal(err)
	}

	_, err := Load(tmpFile)
	if err == nil {
		t.Error("Load() with invalid YAML returned nil error, want error")
	}
}

func TestLoad_EmptyFile(t *testing.T) {
	tmpFile := filepath.Join(t.TempDir(), "empty.yaml")

	if err := os.WriteFile(tmpFile, []byte(""), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(tmpFile)
	if err != nil {
		t.Fatalf("Load() with empty file error = %v, want nil", err)
	}

	// Should have zero values
	if cfg.Server.Port != 0 {
		t.Errorf("Empty config Server.Port = %d, want 0", cfg.Server.Port)
	}
}

func TestLoad_PartialConfig(t *testing.T) {
	tmpFile := filepath.Join(t.TempDir(), "partial.yaml")

	partialYAML := `
server:
  port: 8080
`

	if err := os.WriteFile(tmpFile, []byte(partialYAML), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(tmpFile)
	if err != nil {
		t.Fatalf("Load() with partial config error = %v, want nil", err)
	}

	// Should have server.port but others zero
	if cfg.Server.Port != 8080 {
		t.Errorf("Server.Port = %d, want 8080", cfg.Server.Port)
	}

	if cfg.LLM.OllamaEndpoint != "" {
		t.Errorf("LLM.OllamaEndpoint = %q, want empty (not in partial config)", cfg.LLM.OllamaEndpoint)
	}
}

func TestLoad_LLMConfigDefaults(t *testing.T) {
	tmpFile := filepath.Join(t.TempDir(), "llm_defaults.yaml")

	llmYAML := `
llm:
  ollama_endpoint: "http://custom-ollama:11434"
`

	if err := os.WriteFile(tmpFile, []byte(llmYAML), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(tmpFile)
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}

	if cfg.LLM.OllamaEndpoint != "http://custom-ollama:11434" {
		t.Errorf("OllamaEndpoint = %q, want %q", cfg.LLM.OllamaEndpoint, "http://custom-ollama:11434")
	}

	// Other fields should be zero values when not specified
	if cfg.LLM.QueueSize != 0 {
		t.Errorf("QueueSize = %d, want 0 (zero value)", cfg.LLM.QueueSize)
	}
}

func TestLoadDefault_NoRouterYAML(t *testing.T) {
	// Save original directory
	originalDir, _ := os.Getwd()
	defer os.Chdir(originalDir)

	// Change to temp directory with no router.yaml
	tmpDir := t.TempDir()
	os.Chdir(tmpDir)

	_, err := LoadDefault()
	if err == nil {
		t.Error("LoadDefault() with no router.yaml returned nil error, want error")
	}
}

func TestLoadDefault_WithRouterYAML(t *testing.T) {
	// Save original directory
	originalDir, _ := os.Getwd()
	defer os.Chdir(originalDir)

	// Create temp directory with router.yaml
	tmpDir := t.TempDir()
	os.Chdir(tmpDir)

	yamlContent := `
server:
  port: 7070
`

	if err := os.WriteFile("router.yaml", []byte(yamlContent), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadDefault()
	if err != nil {
		t.Fatalf("LoadDefault() error = %v, want nil", err)
	}

	if cfg.Server.Port != 7070 {
		t.Errorf("Server.Port = %d, want 7070", cfg.Server.Port)
	}
}

func TestConfig_AllFieldTypes(t *testing.T) {
	tmpFile := filepath.Join(t.TempDir(), "types.yaml")

	yamlContent := `
server:
  port: 8080
  read_timeout_ms: 5000
  write_timeout_ms: 10000

llm:
  ollama_endpoint: "http://localhost:11434"
  queue_size: 10
  timeout_ms: 8000

tts:
  enabled: true
  engine: kokoro
  output_format: wav
  voice: test_voice
  sample_rate: 24000
  kokoro:
    base_url: "http://localhost:8000"
    timeout_s: 10

context:
  idle_timeout_s: 120
  cleanup_interval_s: 30
  max_sessions: 512
`

	if err := os.WriteFile(tmpFile, []byte(yamlContent), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(tmpFile)
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}

	// Verify all field types parsed correctly
	if cfg.Server.Port != 8080 {
		t.Errorf("int field: Port = %d, want 8080", cfg.Server.Port)
	}

	if cfg.LLM.OllamaEndpoint != "http://localhost:11434" {
		t.Errorf("string field: OllamaEndpoint = %q, want %q", cfg.LLM.OllamaEndpoint, "http://localhost:11434")
	}

	if cfg.LLM.QueueSize != 10 {
		t.Errorf("int field: QueueSize = %d, want 10", cfg.LLM.QueueSize)
	}

	if cfg.TTS.Enabled != true {
		t.Errorf("bool field: Enabled = %v, want true", cfg.TTS.Enabled)
	}
}
