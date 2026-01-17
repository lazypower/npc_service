package llm

import (
	"context"
	"testing"
	"time"
)

func TestNewClientDefaultsTimeout(t *testing.T) {
	client := NewClient(Config{BaseURL: "http://example.com", Model: "test"})
	if client.HTTPClient == nil {
		t.Fatalf("expected http client")
	}
	if client.HTTPClient.Timeout != 60*time.Second {
		t.Fatalf("expected default timeout 60s, got %v", client.HTTPClient.Timeout)
	}
}

func TestMockClientGenerate(t *testing.T) {
	mock := NewMockClient()
	mock.SetResponse("hello", "world")

	resp, err := mock.Generate(context.Background(), "hello there")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if resp != "world" {
		t.Fatalf("expected response world, got %s", resp)
	}
}
