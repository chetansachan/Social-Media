package repository

import (
	"testing"
)

// A browser sends a useful Content-Type, but curl and some Windows clients
// send application/octet-stream, so the store sniffs instead of trusting it.
func TestNormalizeMediaType(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	webp := []byte("RIFF\x24\x00\x00\x00WEBPVP8 ")

	tests := []struct {
		name     string
		data     []byte
		declared string
		want     string
		ok       bool
	}{
		{"declared image wins", png, "image/png", "image/png", true},
		{"declared video wins", []byte("\x00\x00\x00\x18ftypmp42"), "video/mp4", "video/mp4", true},
		{"sniffs an unlabeled png", png, "application/octet-stream", "image/png", true},
		{"sniffs a webp", webp, "", "image/webp", true},
		{"rejects text", []byte("just some words"), "text/plain", "", false},
		{"rejects a pdf", []byte("%PDF-1.7\n"), "application/pdf", "", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := normalizeMediaType(tc.data, tc.declared)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("normalizeMediaType(%q) = (%q, %v), want (%q, %v)", tc.declared, got, ok, tc.want, tc.ok)
			}
		})
	}
}
