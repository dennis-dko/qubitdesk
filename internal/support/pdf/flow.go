package pdf

import "slices"

// Block is something a document says: a paragraph, a list, a table. Set into a
// flow it becomes the lines it needs there.
type Block interface {
	// set puts the block under what stands in a flow already.
	set(in *flow)

	// measure is how wide the block would like to be, and the least it can do with
	// before its words are divided.
	measure(with *hands) (least, most float64)
}

// flow is where blocks are set, one under another, as wide as it is and as long
// as it takes.
type flow struct {
	*hands

	wide float64
	// tall is how high anything in it may be that cannot be divided: a page's.
	tall float64
	// most is as far down as the pages there may be still reach. What would stand
	// under it is never printed, and not set either.
	most float64

	parts []placed
	down  float64

	// over is the room the first block wants over it, for whoever puts the flow
	// under something, and gap what the last one leaves under it.
	over, gap float64

	aside []aside
	keep  bool
}

// aside is a picture the words go on beside: how far in it reaches from its side
// of the flow, and how far down.
type aside struct {
	right    bool
	in, down float64
}

const (
	// narrow is the least room words go on beside a picture in, in points. In less
	// they go on under it.
	narrow = 60

	// offSide and offUnder are how far off a picture the words beside it stay, and
	// those under it.
	offSide  = 10
	offUnder = 4
)

// done are the parts everything set became.
func (f *flow) done() stack {
	f.clear()

	return stack{parts: f.parts, high: f.down}
}

// begin leaves the room between two blocks: what the last one leaves under it or
// what the next one wants over it, whichever is more.
func (f *flow) begin(over float64) {
	if len(f.parts) == 0 {
		f.over = max(f.over, over)
	} else {
		f.down += max(f.gap, over)
	}

	f.gap = 0
}

// put adds a part where the flow has come to, x in from its left edge.
func (f *flow) put(one part, x float64) {
	f.parts = append(f.parts, placed{part: one, x: x, y: f.down, needs: one.height(), keep: f.keep})
}

// add adds a part and goes on under it.
func (f *flow) add(one part) {
	f.put(one, 0)
	f.down += one.height()
}

// full says whether the flow has come to where nothing more is printed.
func (f *flow) full() bool { return f.down > f.most }

// taken is how much of the flow's width is a picture's here, at either side.
func (f *flow) taken() (left, right float64) {
	f.aside = slices.DeleteFunc(f.aside, func(each aside) bool { return each.down <= f.down })

	for _, each := range f.aside {
		if each.right {
			right = max(right, each.in)
		} else {
			left = max(left, each.in)
		}
	}

	return left, right
}

// stand puts a picture at its side of the flow, for the words that follow to go on
// beside: as far up as there is room for it between the ones that stand already.
func (f *flow) stand(one atom) {
	left, right := f.taken()
	for left+right > 0 && f.wide-left-right < one.wide {
		f.pass()

		left, right = f.taken()
	}

	at, x, in := one.picture.Beside == AtRight, left, left
	if at {
		x, in = f.wide-right-one.wide, right
	}

	f.put(drawing{of: one.picture.Picture, wide: one.wide, high: one.high, to: one.look.Link}, x)
	f.aside = append(f.aside, aside{right: at, in: in + one.wide + offSide, down: f.down + one.high + offUnder})
}

// room is where a line begins here, beside the pictures words go on beside, and
// how much room it has - under them where that is next to none.
func (f *flow) room() (left, wide float64) {
	for {
		left, right := f.taken()
		if left+right == 0 || f.wide-left-right >= narrow {
			return left, f.wide - left - right
		}

		f.pass()
	}
}

// pass goes on under the picture that ends first.
func (f *flow) pass() {
	next := 0.0

	for _, each := range f.aside {
		if each.down > f.down && (next == 0 || each.down < next) {
			next = each.down
		}
	}

	f.down = max(f.down, next)
}

// clear goes on under every picture, which is where all but words stand.
func (f *flow) clear() {
	for _, each := range f.aside {
		f.down = max(f.down, each.down)
	}

	f.aside = nil
}

// within is a flow for what stands inside something else, less wide by what is
// around it.
func (f *flow) within(wide, less float64) *flow {
	return &flow{hands: f.hands, wide: max(wide, 1), tall: max(f.tall-less, 1), most: f.most}
}

// setIn sets blocks into a flow of their own.
func setIn(in *flow, blocks []Block) stack {
	for _, each := range blocks {
		if in.full() {
			break
		}

		each.set(in)
	}

	return in.done()
}

// measured is how wide blocks under one another are, the widest of them.
func measured(with *hands, blocks []Block) (least, most float64) {
	for _, each := range blocks {
		small, large := each.measure(with)
		least, most = max(least, small), max(most, large)
	}

	return least, most
}
