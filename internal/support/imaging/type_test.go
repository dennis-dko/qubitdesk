package imaging_test

import (
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/support/imaging"
)

// TestOnlyWhatABrowserShowsIsAPicture holds the type of a file to its first bytes,
// and an SVG to being none, because it is a page that can carry a script.
func TestOnlyWhatABrowserShowsIsAPicture(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ name, content, want string }{
		{"a PNG", "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR", "image/png"},
		{"a JPEG", "\xFF\xD8\xFF\xE0\x00\x10JFIF", "image/jpeg"},
		{"a GIF", "GIF89a\x01\x00\x01\x00", "image/gif"},
		{"a WebP", "RIFF\x1a\x00\x00\x00WEBPVP8L", "image/webp"},
		{"a bitmap", "BM\x3a\x00\x00\x00", "image/bmp"},
		{"an SVG", `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`, ""},
		{"an SVG behind its XML", `<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"/>`, ""},
		{"a page", "<!DOCTYPE html><title>PNG</title>", ""},
		{"a PDF", "%PDF-1.7", ""},
		{"words that name one", "PNG", ""},
		{"a PNG cut off in its sign", "\x89PNG", ""},
		{"nothing", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := imaging.TypeOf([]byte(tc.content)); got != tc.want {
				t.Errorf("%s is %q, want %q", tc.name, got, tc.want)
			}
		})
	}
}
