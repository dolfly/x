package redirect

import (
	"testing"
	"time"

	xmd "github.com/dolfly/x/metadata"
)

func TestParseMetadata_Defaults(t *testing.T) {
	h := &redirectHandler{}

	if err := h.parseMetadata(xmd.NewMetadata(nil)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if h.md.readTimeout <= 0 {
		t.Error("expected positive default readTimeout")
	}
	if h.md.idleTimeout != 0 {
		t.Errorf("expected idleTimeout disabled (0) by default, got %v", h.md.idleTimeout)
	}
}

func TestParseMetadata_IdleTimeout(t *testing.T) {
	h := &redirectHandler{}

	if err := h.parseMetadata(xmd.NewMetadata(map[string]any{
		"idleTimeout": "30s",
	})); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if h.md.idleTimeout != 30*time.Second {
		t.Errorf("expected 30s idleTimeout, got %v", h.md.idleTimeout)
	}
}

func TestParseMetadata_IdleTimeoutNegativeDisabled(t *testing.T) {
	h := &redirectHandler{}

	if err := h.parseMetadata(xmd.NewMetadata(map[string]any{
		"idleTimeout": "-1s",
	})); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if h.md.idleTimeout != 0 {
		t.Errorf("expected negative idleTimeout to disable (0), got %v", h.md.idleTimeout)
	}
}
