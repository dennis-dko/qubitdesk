package pdf

// stretch is as much of a line as is drawn in one go: words under one look, or a
// picture.
type stretch struct {
	look *Look
	set  []letter

	x, wide float64

	picture *Picture
	high    float64
}

// line sets atoms as a line: left in from the flow's edge, with room for it, and
// the words set apart from one side to the other where that is asked and it is not
// the paragraph's last.
func (f *flow) line(said []atom, align Align, left, room float64, last bool) {
	made := line{}
	made.up, made.high = lineHeight(said)

	// The space behind a line's last word is nobody's to see.
	for len(said) > 0 && (said[len(said)-1].space || said[len(said)-1].beside()) {
		said = said[:len(said)-1]
	}

	wide, spaces := 0.0, 0

	for i, each := range said {
		if each.beside() {
			continue
		}

		wide += each.wide

		if each.space && i > 0 {
			spaces++
		}
	}

	x, more := left, 0.0

	switch {
	case align == Center:
		x += (room - wide) / 2
	case align == Right:
		x += room - wide
	case align == Justified && !last && spaces > 0:
		more = (room - wide) / float64(spaces)
	}

	apart := true

	for i, each := range said {
		if each.beside() {
			continue
		}

		at := len(made.stretches) - 1

		switch {
		case each.picture != nil:
			made.stretches = append(made.stretches, stretch{
				look: each.look, x: x, wide: each.wide, high: each.high, picture: each.picture.Picture,
			})
			apart = true
		case !apart && made.stretches[at].look == each.look:
			made.stretches[at].set = append(made.stretches[at].set, each.set...)
			made.stretches[at].wide += each.wide
		default:
			made.stretches = append(made.stretches, stretch{
				look: each.look, x: x, wide: each.wide, set: append([]letter(nil), each.set...),
			})
			apart = false
		}

		x += each.wide

		// Words set apart are drawn one by one, and what is under them or behind them
		// goes on to the next.
		if each.space && i > 0 && more != 0 {
			x += more
			made.stretches[len(made.stretches)-1].wide += more
			apart = true
		}
	}

	f.add(made)
}

// lineHeight is how far under its upper edge the words of a line stand, and how
// high it is: as the largest of its letters asks, whatever stands over the line or
// under it, and as high as its pictures.
func lineHeight(said []atom) (up, high float64) {
	down := 0.0

	for _, each := range said {
		switch {
		case each.beside():
		case each.picture != nil:
			up = max(up, each.high)
		default:
			size := each.look.Size
			if size == 0 {
				size = textSize
			}

			up, down = max(up, size*lineUp), max(down, size*(leading-lineUp))
		}
	}

	if up+down == 0 {
		up, down = textSize*lineUp, textSize*(leading-lineUp)
	}

	return up, up + down
}

// lineUp is how much of a line's height is over the letters' foot, as a share of
// their size: the reach of the letters themselves, and half of what is left.
const lineUp = 1.06

func (l line) draw(on *page, x, y float64) {
	for _, each := range l.stretches {
		each.draw(on, x+each.x, y+l.up)
	}
}

// draw draws the stretch from x on, its letters standing at y.
func (s stretch) draw(on *page, x, y float64) {
	top, high := y-s.high, s.high

	if s.picture != nil {
		on.picture(s.picture, x, top, s.wide, s.high)
	} else {
		top, high = s.write(on, x, y)
	}

	on.lead(x, top, s.wide, high, s.look.Link)
}

// write draws the stretch's words with what is behind them and the lines under and
// through them, and says where they stand.
func (s stretch) write(on *page, x, y float64) (top, high float64) {
	face, size := s.look.face(), s.look.size()
	around := size

	if s.look.Raised || s.look.Lowered {
		around = size / scriptSize
	}

	if s.look.Raised {
		y -= around * raise
	} else if s.look.Lowered {
		y += around * sink
	}

	reach := (*on.of.hands)[face]
	top, high = y-reach.up*size, (reach.up+reach.down)*size

	if s.look.Ground != "" {
		on.fill(x, top, s.wide, high, s.look.Ground)
	}

	on.write(s.set, face, size, x, y, s.look.Color)

	thick := size / 18

	if s.look.Underline {
		on.fill(x, y+size*0.12, s.wide, thick, s.look.Color)
	}

	if s.look.Strike {
		on.fill(x, y-size*0.27, s.wide, thick, s.look.Color)
	}

	return top, high
}
