package pdf

// Table is rows of cells.
type Table struct {
	Rows [][]Cell

	// Shares are how the columns divide the whole width between them, for a table
	// whose columns stand in one place whatever they hold. Where they are not said, a
	// column is as wide as what it holds asks for.
	Shares []float64

	// Lines is the colour of the lines around the cells, which have none where it is
	// not said, and Room what is free around the words in each.
	Lines Color
	Room  Room

	Over, Under float64
}

// Cell is one cell of a table.
type Cell struct {
	Blocks []Block
	Ground Color

	// Columns and Rows are how many of either the cell covers, one where nothing is
	// said.
	Columns, Rows int
}

// field is a cell where it stands: from which column and row on, and how many of
// either it covers.
type field struct {
	column, columns, row, rows int

	blocks []Block
	ground Color
	inside part
}

// fields finds each cell its place, past the ones that reach down into its row,
// and says how many columns that makes. A cell said to cover a column that is one
// of theirs ends before it, or the two would stand on one another.
func (t Table) fields() (all []field, columns int) {
	// free is the row each column is free from.
	var free []int

	for y, row := range t.Rows {
		x := 0

		for _, cell := range row {
			for x < len(free) && free[x] > y {
				x++
			}

			made := field{
				column: x, row: y, rows: min(max(cell.Rows, 1), len(t.Rows)-y), blocks: cell.Blocks, ground: cell.Ground,
			}

			for made.columns < max(cell.Columns, 1) {
				if x == len(free) {
					free = append(free, 0)
				}

				if free[x] > y {
					break
				}

				free[x] = y + made.rows
				made.columns++
				x++
			}

			all = append(all, made)
		}
	}

	return all, len(free)
}

// wishes are how wide each column would like to be and the least it can do with. A
// cell over several asks of all of them what they do not have between them yet.
func (t Table) wishes(with *hands, all []field, columns int) (least, most []float64) {
	least, most = make([]float64, columns), make([]float64, columns)
	around := t.Room.Left + t.Room.Right

	for _, several := range []bool{false, true} {
		for _, each := range all {
			if each.columns > 1 != several {
				continue
			}

			small, large := measured(with, each.blocks)
			widen(least[each.column:each.column+each.columns], small+around)
			widen(most[each.column:each.column+each.columns], large+around)
		}
	}

	return least, most
}

// widen has columns come to a width between them, each by the same.
func widen(columns []float64, wide float64) {
	if missing := wide - sum(columns); missing > 0 {
		for i := range columns {
			columns[i] += missing / float64(len(columns))
		}
	}
}

func sum(lengths []float64) float64 {
	all := 0.0
	for _, each := range lengths {
		all += each
	}

	return all
}

// widths are how wide the columns are in the room there is.
func (t Table) widths(with *hands, all []field, columns int, room float64) []float64 {
	if len(t.Shares) == columns {
		whole, out := sum(t.Shares), make([]float64, columns)
		for i, share := range t.Shares {
			out[i] = room * share / whole
		}

		return out
	}

	least, most := t.wishes(with, all, columns)

	// One endless word is not to take the room of every other column.
	for i := range least {
		least[i] = min(least[i], room/2)
	}

	if small := sum(least); small >= room {
		for i := range least {
			least[i] *= room / small
		}

		return least
	}

	return levelled(least, most, room)
}

// levelled are widths that come to no more than the room: every column as wide as
// every other, but none wider than it would like to be nor less wide than it can do
// with. So a column of short words keeps them on one line beside one that holds a
// story, and a table there is room enough for is no wider than what it says.
func levelled(least, most []float64, room float64) []float64 {
	at := func(level float64) []float64 {
		out := make([]float64, len(least))
		for i := range out {
			out[i] = max(least[i], min(most[i], level))
		}

		return out
	}

	// The wider the level the more they come to, so it is found by halves, which
	// are far under a hundredth of a point after so many.
	low, high := 0.0, room
	for range 40 {
		if middle := (low + high) / 2; sum(at(middle)) > room {
			high = middle
		} else {
			low = middle
		}
	}

	return at(low)
}

func (t Table) measure(with *hands) (least, most float64) {
	all, columns := t.fields()
	small, large := t.wishes(with, all, columns)

	return sum(small), sum(large)
}

func (t Table) set(in *flow) {
	// A row is as high as the room in it at the least, so more of them than this
	// are more than is ever printed.
	most := in.most / max(t.Room.Top+t.Room.Bottom, 1)
	t.Rows = t.Rows[:min(len(t.Rows), int(most)+1)]

	all, columns := t.fields()
	if columns == 0 {
		return
	}

	in.begin(t.Over)
	in.clear()

	made := grid{of: t, tall: in.tall, edges: []float64{0}}
	for _, wide := range t.widths(in.hands, all, columns, in.wide) {
		made.edges = append(made.edges, made.edges[len(made.edges)-1]+wide)
	}

	for _, each := range all {
		wide := made.edges[each.column+each.columns] - made.edges[each.column]
		each.inside = setIn(in.within(wide-t.Room.Left-t.Room.Right, t.Room.Top+t.Room.Bottom), each.blocks)
		made.fields = append(made.fields, each)
	}

	in.add(made.settled(len(t.Rows)))
	in.gap = t.Under
}

// grid is a table as it is set: where its columns begin and the last one ends, how
// high its rows are, and its cells.
type grid struct {
	of     Table
	fields []field
	edges  []float64
	rows   []float64
	tall   float64
}

// settled is the grid with its rows as high as what they hold. What a cell over
// several needs beyond that, the last of them gives.
func (g grid) settled(rows int) grid {
	g.rows = make([]float64, rows)
	around := g.of.Room.Top + g.of.Room.Bottom

	for _, several := range []bool{false, true} {
		for _, each := range g.fields {
			if each.rows > 1 != several {
				continue
			}

			last := each.row + each.rows - 1
			g.rows[last] += max(0, each.inside.height()+around-sum(g.rows[each.row:last+1]))
		}
	}

	return g
}

func (g grid) height() float64 { return sum(g.rows) }

func (g grid) draw(on *page, x, y float64) {
	for _, each := range g.fields {
		left, right := x+g.edges[each.column], x+g.edges[each.column+each.columns]
		top := y + sum(g.rows[:each.row])
		bottom := top + sum(g.rows[each.row:each.row+each.rows])

		if each.ground != "" {
			on.fill(left, top, right-left, bottom-top, each.ground)
		}

		each.inside.draw(on, left+g.of.Room.Left, top+g.of.Room.Top)

		if g.of.Lines == "" {
			continue
		}

		on.fill(left, top, right-left+hair, hair, g.of.Lines)
		on.fill(left, bottom, right-left+hair, hair, g.of.Lines)
		on.fill(left, top, hair, bottom-top, g.of.Lines)
		on.fill(right, top, hair, bottom-top, g.of.Lines)
	}
}

func (g grid) cut(room float64, must bool) (fits, rest part) {
	if g.height() <= room {
		return g, nil
	}

	row, top := 0, 0.0
	for top+g.rows[row] <= room {
		top += g.rows[row]
		row++
	}

	// A row is divided only where no page has room for all of it - or where this
	// is the page it was to stand on.
	if must && row == 0 || g.rows[row] > g.tall {
		upper, lower, some := g.divide(row, room, true, must && row == 0)
		if some {
			if len(lower.rows) == 0 {
				return upper, nil
			}

			return upper, lower
		}
	}

	if row == 0 {
		return nil, g
	}

	upper, lower, _ := g.divide(row, top, false, false)

	return upper, lower
}

// divide cuts the grid at a height: over a row, or through it, and says whether that
// gives the upper part anything of the row. A cell that reaches across is divided
// between the two.
func (g grid) divide(row int, at float64, through, must bool) (upper, lower grid, some bool) {
	upper, lower = g, g
	upper.fields, lower.fields = nil, nil

	left := false

	for _, each := range g.fields {
		if each.row+each.rows <= row {
			upper.fields = append(upper.fields, each)

			continue
		}

		if each.row > row || each.row == row && !through {
			each.row -= row
			lower.fields = append(lower.fields, each)

			continue
		}

		over, under := each.inside.cut(at-sum(g.rows[:each.row])-g.of.Room.Top-g.of.Room.Bottom, must)
		first, last := each, each

		first.inside, first.rows = over, row-each.row
		if through {
			first.rows++
		}

		last.inside, last.row, last.rows = under, 0, each.row+each.rows-row

		if over == nil {
			first.inside = stack{}
		} else if each.row == row {
			some = true
		}

		if under == nil {
			last.inside = stack{}
		} else {
			left = true
		}

		upper.fields, lower.fields = append(upper.fields, first), append(lower.fields, last)
	}

	rows := row
	if through {
		rows++
	}

	// All of the row is given: what is left begins with the next one.
	if through && !left {
		upper, lower, _ = g.divide(row+1, at, false, false)

		return upper, lower, some
	}

	return upper.settled(rows), lower.settled(len(g.rows) - row), some
}
