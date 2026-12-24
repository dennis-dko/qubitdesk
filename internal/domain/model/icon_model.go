package model

import "slices"

// Icon is what an entry is told apart by at a glance, drawn before its name:
// one of the drawings QubitDesk brings, in one of its colours, or a picture of
// the installation's own. The zero value is no icon.
type Icon struct {
	// Name is the drawing, one of IconNames.
	Name string

	// Tone is the drawing's colour, one of IconTones, and empty for the colour
	// of the text beside it.
	Tone string

	// Picture is a picture in place of a drawing, a data URI of a PNG or a JPEG
	// no larger than IconSize either way. It brings its own colours, so it has
	// no Tone.
	Picture string
}

// IconSize is the longest side of a picture kept as an icon, in pixels: an icon
// is drawn 20 pixels high at the most, on a screen of up to three device pixels
// to one. It is small on purpose, because it comes with every list its entry is
// in.
const IconSize = 64

// Kept reports whether the icon is one an entry can have: none, a drawing there
// is in a colour there is, or a picture with nothing beside it.
func (i Icon) Kept() bool {
	if i.Name == "" || i.Picture != "" {
		return i.Name == "" && i.Tone == ""
	}

	return slices.Contains(IconNames(), i.Name) && (i.Tone == "" || slices.Contains(IconTones(), i.Tone))
}

// IconNames lists the drawings, in the order they are offered. Each is a symbol
// of that name in the web package's icon.svg; a name an entry carries is never
// taken away again, or the entry would be drawn without its icon.
func IconNames() []string {
	return []string{
		// Marks, and how urgent something is.
		"dot", "square", "diamond", "star", "flag", "bookmark", "tag",
		"highest", "high", "even", "low", "lowest",
		// What becomes of a ticket.
		"inbox", "letter", "letter-open", "clock", "hourglass", "bell", "play", "pause", "check", "cross",
		"smile", "frown", "forbidden", "trash", "merge", "lock", "unlock", "archive", "eye", "pencil", "cycle", "back",
		// What it is about.
		"question", "exclamation", "info", "warning", "fire", "bug", "wrench", "gear", "phone", "chat", "headset",
		"cart", "exchange", "bolt", "shield", "key", "coin", "calendar", "bulb", "book", "document",
		"clip",
		// Who has it.
		"folder", "person", "people", "pulse", "briefcase", "truck", "globe",
		// What a service desk looks after.
		"tower", "screen", "laptop", "mobile", "server", "database", "drive", "printer", "chip", "router",
		"wireless", "network", "cloud", "disc", "window", "keyboard", "mouse", "camera", "box", "pin", "building",
		"door", "gauge", "plug",
	}
}

// IconTones lists the colours a drawing can have, by the names the page has them
// under. The colours themselves are the page's, one for a light and one for a
// dark ground.
func IconTones() []string {
	return []string{"red", "orange", "yellow", "green", "teal", "blue", "violet", "grey"}
}
