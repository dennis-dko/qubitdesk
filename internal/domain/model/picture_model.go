package model

import "time"

// Picture is the picture an account chose to be shown by.
//
// Image is the copy the interface draws: the part its owner picked, scaled to
// fit PictureSize and written out again as a PNG data URI. Source is the picture
// that part was cut from, kept so that another part can be chosen later, as
// another part of a logo can - the maintainer's choice on 2026-12-06. It is
// written out again too, no larger than PictureSourceSize, so whatever its
// camera wrote into the file is not kept with it, a place among it. Crop is the
// part of Source that Image shows.
//
// A picture kept before sources were has no Source, and its own copy is what
// another part is chosen from.
//
// One per account at most. A new one replaces the one before.
type Picture struct {
	UserID    uint
	Image     string
	Source    string
	Crop      Crop
	UpdatedAt time.Time
}

// PictureSize is the longest side of the copy kept, in pixels: room for the
// round 44 pixels the bar draws it at on a screen of three device pixels to
// one, and for the larger preview on My account.
const PictureSize = 192

// PictureSourceSize is the longest side of the picture kept to choose another
// part from, in pixels: the size the page sends a photograph at, which leaves
// a part a fifth of the way across still larger than the copy made from it.
const PictureSourceSize = 1024
