package imaging

import "net/http"

// TypeOf is the media type of a picture a browser shows by itself, read off the first
// bytes of its content rather than off what its sender called it, and nothing where
// the content is no such picture. An SVG is none: it is a page, and can carry a
// script.
func TypeOf(content []byte) string {
	switch shown := http.DetectContentType(content); shown {
	case "image/bmp", "image/gif", "image/jpeg", "image/png", "image/webp":
		return shown
	default:
		return ""
	}
}
