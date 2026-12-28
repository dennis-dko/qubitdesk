package model

import "net/url"

// IsWebAddress reports whether an address is an http or https one, the only two a link may
// safely point at.
func IsWebAddress(raw string) bool {
	parsed, err := url.Parse(raw)

	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
}
