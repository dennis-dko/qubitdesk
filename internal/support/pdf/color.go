package pdf

import (
	"math"
	"strconv"
)

// Color is a colour as a page writes one, #1d2939; none where nothing is said.
type Color string

// ink writes a colour as a PDF does, by how much light there is of red, green and
// blue, and black where it is none.
func (c Color) ink() string {
	value, err := strconv.ParseUint(string(c[min(1, len(c)):]), 16, 24)
	if err != nil || len(c) != 7 {
		return "0 0 0"
	}

	// To the thousandth, which tells every one of its steps from the next.
	share := func(shift int) string {
		return strconv.FormatFloat(math.Round(float64(value>>shift&0xFF)*1000/255)/1000, 'f', -1, 64)
	}

	return share(16) + " " + share(8) + " " + share(0)
}
