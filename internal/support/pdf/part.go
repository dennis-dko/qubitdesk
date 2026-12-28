package pdf

import "slices"

// part is something set already, as wide and as high as it is: a line, a picture, a
// table. A page is filled with parts, and one that does not fit is cut where the
// page ends.
type part interface {
	height() float64

	// draw draws it with its upper left corner at x and y.
	draw(on *page, x, y float64)

	// cut divides it into what fits into the room there is and the rest, either of
	// them nil where there is nothing of it. With must something is given for the
	// room however little that is: a page that holds nothing would be followed by
	// one just like it, for ever.
	cut(room float64, must bool) (fits, rest part)
}

// placed is a part where it stands in a stack.
type placed struct {
	part

	x, y float64
	// needs is how much room there has to be under y for it to stand on a page: its
	// height.
	needs float64
	// keep says that no page ends in it or right under it, as under a heading.
	keep bool
}

// stack is parts under one another, from the first one down, though a picture may
// stand beside the lines that follow it.
type stack struct {
	parts []placed
	high  float64
}

func (s stack) height() float64 { return s.high }

func (s stack) draw(on *page, x, y float64) {
	for _, each := range s.parts {
		each.draw(on, x+each.x, y+each.y)
	}
}

func (s stack) cut(room float64, must bool) (fits, rest part) {
	if s.high <= room {
		return s, nil
	}

	at := slices.IndexFunc(s.parts, func(each placed) bool { return each.y+each.needs > room })
	if at < 0 {
		return s, nil
	}

	broken, first := s.parts[at], must && at == 0

	var upper, lower part
	if !broken.keep || first {
		upper, lower = broken.cut(room-broken.y, first)
	}

	if upper == nil {
		// Nothing of it fits, and what is to stand on one page with it goes along,
		// unless that is all there is.
		before := at
		for before > 0 && s.parts[before-1].keep {
			before--
		}

		if before > 0 || !must {
			at = before
		}

		if at == 0 {
			return nil, s
		}

		return s.upTo(at, nil), s.from(at, s.parts[at].part)
	}

	if lower == nil {
		at++
		if at == len(s.parts) {
			return s, nil
		}

		return s.upTo(at, nil), s.from(at, s.parts[at].part)
	}

	return s.upTo(at, upper), s.from(at, lower)
}

// upTo is the stack down to a part, and of that part what fits, if any does.
func (s stack) upTo(at int, fits part) stack {
	made := stack{parts: slices.Clone(s.parts[:at])}

	if fits != nil {
		last := s.parts[at]
		last.part, last.needs = fits, fits.height()
		made.parts = append(made.parts, last)
	}

	for _, each := range made.parts {
		made.high = max(made.high, each.y+each.needs)
	}

	return made
}

// from is the stack from a part on, of which first is what is left.
func (s stack) from(at int, first part) stack {
	whole := s.parts[at]
	// How much higher everything under the part stands now: by what stood over it,
	// and by what of it stands on the page before.
	gone := whole.y + whole.height() - first.height()

	made := stack{parts: slices.Clone(s.parts[at:]), high: s.high - gone}
	made.parts[0].part, made.parts[0].needs = first, first.height()

	for i := range made.parts {
		made.parts[i].y -= gone
	}

	made.parts[0].y = 0

	return made
}

// line is words beside one another, and the pictures among them.
type line struct {
	stretches []stretch
	// up is how far its words' line is under its upper edge.
	up, high float64
}

func (l line) height() float64 { return l.high }

func (l line) cut(room float64, must bool) (fits, rest part) { return whole(l, room, must) }

// whole is a part that is never divided.
func whole(one part, room float64, must bool) (fits, rest part) {
	if must || one.height() <= room {
		return one, nil
	}

	return nil, one
}

// drawing is a picture standing by itself, beside the lines that go on next to it.
type drawing struct {
	of         *Picture
	wide, high float64
	// to is where it leads when it is pressed.
	to string
}

func (d drawing) height() float64 { return d.high }

func (d drawing) draw(on *page, x, y float64) {
	on.picture(d.of, x, y, d.wide, d.high)
	on.lead(x, y, d.wide, d.high, d.to)
}

func (d drawing) cut(room float64, must bool) (fits, rest part) { return whole(d, room, must) }

// boxed is a part with something around it.
type boxed struct {
	inside part
	around Box
	wide   float64
}

func (b boxed) height() float64 {
	return b.around.Room.Top + b.inside.height() + b.around.Room.Bottom
}

func (b boxed) draw(on *page, x, y float64) {
	if b.around.Ground != "" {
		on.fill(x, y, b.wide, b.height(), b.around.Ground)
	}

	if b.around.Bar != "" {
		on.fill(x, y, barWide, b.height(), b.around.Bar)
	}

	b.inside.draw(on, x+b.around.Room.Left, y+b.around.Room.Top)
}

func (b boxed) cut(room float64, must bool) (fits, rest part) {
	if b.height() <= room {
		return b, nil
	}

	upper, lower := b.inside.cut(room-b.around.Room.Top-b.around.Room.Bottom, must)
	if upper == nil {
		return nil, b
	}

	above := b
	above.inside = upper

	if lower == nil {
		return above, nil
	}

	below := b
	below.inside = lower

	return above, below
}

// stroke is a thin line across, with room over and under it.
type stroke struct {
	wide, high float64
	in         Color
}

func (s stroke) height() float64                               { return s.high }
func (s stroke) draw(on *page, x, y float64)                   { on.fill(x, y+s.high/2, s.wide, hair, s.in) }
func (s stroke) cut(room float64, must bool) (fits, rest part) { return whole(s, room, must) }

const (
	// hair is how thick the lines around a table are and the one across a page, in
	// points, and barWide the bar beside a quote.
	hair    = 0.5
	barWide = 2.25
)
