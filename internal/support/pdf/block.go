package pdf

// Room is what is left free around something, in points.
type Room struct {
	Top, Right, Bottom, Left float64
}

// Box is blocks with something around them: a ground behind them, a bar down their
// left side, and room between either and the words.
type Box struct {
	Blocks []Block

	Ground, Bar Color
	Room        Room

	Over, Under float64
}

func (b Box) set(in *flow) {
	in.begin(b.Over)
	in.clear()

	inside := in.within(in.wide-b.Room.Left-b.Room.Right, b.Room.Top+b.Room.Bottom)
	in.add(boxed{inside: setIn(inside, b.Blocks), around: b, wide: in.wide})
	in.gap = b.Under
}

func (b Box) measure(with *hands) (least, most float64) {
	least, most = measured(with, b.Blocks)
	around := b.Room.Left + b.Room.Right

	return least + around, most + around
}

// Rule is a line across.
type Rule struct {
	Color Color

	Over, Under float64
}

func (r Rule) set(in *flow) {
	in.begin(r.Over)
	in.clear()
	in.add(stroke{wide: in.wide, high: hair, in: r.Color})
	in.gap = r.Under
}

func (Rule) measure(*hands) (least, most float64) { return 0, 0 }

// Together is blocks no page ends in or under, unless they are more than a page
// holds: a heading stands whole, and on the page with the first of what it is the
// heading of.
type Together struct {
	Blocks []Block
}

func (t Together) set(in *flow) {
	before := in.keep
	in.keep = true

	for _, each := range t.Blocks {
		each.set(in)
	}

	in.keep = before
}

func (t Together) measure(with *hands) (least, most float64) { return measured(with, t.Blocks) }

// List is entries under one another, each behind its mark.
type List struct {
	Entries []Entry

	Over, Under float64
}

// Entry is one entry of a list: its mark - a dot, a number - and what it says.
type Entry struct {
	Mark   string
	Blocks []Block
}

const (
	// indent is how far in the entries of a list stand at the least, in points, and
	// marked how far from them their marks do.
	indent = 17
	marked = 5
)

// inside is how far in the entries stand: far enough for the widest of their marks.
func (l List) inside(with *hands) float64 {
	in := float64(indent)

	for _, each := range l.Entries {
		_, wide := markOf(each).measure(with)
		in = max(in, wide+marked)
	}

	return in
}

func markOf(entry Entry) Paragraph {
	return Paragraph{Words: []Words{{Text: entry.Mark}}}
}

func (l List) set(in *flow) {
	in.begin(l.Over)
	in.clear()

	// In a cell with next to no room the words have half of what there is.
	far := min(l.inside(in.hands), in.wide/2)

	for i, each := range l.Entries {
		if in.full() {
			break
		}

		if i > 0 {
			in.begin(0)
		}

		inside := in.within(in.wide-far, 0)
		said := setIn(inside, each.Blocks)

		// The mark stands on the entry's first line, wherever a page puts that.
		mark := in.within(far-marked, 0)
		markOf(each).set(mark)

		at := in.down
		shown := mark.done()
		_, wide := markOf(each).measure(in.hands)

		in.parts = append(in.parts, placed{
			part: shown, x: max(far-marked-wide, 0), y: at, needs: shown.height(), keep: true,
		})

		for _, one := range said.parts {
			one.x += far
			one.y += at
			one.keep = one.keep || in.keep
			in.parts = append(in.parts, one)
		}

		in.down = at + max(said.height(), shown.height())
		in.gap = between
	}

	in.gap = l.Under
}

// between is the room between two entries of a list.
const between = 1.5

func (l List) measure(with *hands) (least, most float64) {
	for _, each := range l.Entries {
		small, large := measured(with, each.Blocks)
		least, most = max(least, small), max(most, large)
	}

	far := l.inside(with)

	return least + far, most + far
}
