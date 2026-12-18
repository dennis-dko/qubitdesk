package rest

import (
	"strconv"
	"strings"

	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// DefaultPageSize is what a request for a paged listing that names no limit
// gets, so that no listing is read whole for a client that never asked for a
// page. MaxPageSize is a refusal rather than a ceiling that quietly applies: a
// list that does not match what was asked for is worse than a plain no.
const (
	DefaultPageSize = 100
	MaxPageSize     = 500
)

// ascendingOf reads ?order=, asc or desc, descending when it is not given.
func ascendingOf(c *gofr.Context) (bool, error) {
	switch c.Param("order") {
	case "", "desc":
		return false, nil
	case "asc":
		return true, nil
	default:
		return false, apperror.InvalidFields("order")
	}
}

// pageOf reads the paging parameters, applying the default and refusing a page
// larger than the maximum.
func pageOf(c *gofr.Context) (limit, offset uint, err error) {
	limit, err = queryCount(c, "limit")
	if err != nil {
		return 0, 0, err
	}

	if limit == 0 {
		limit = DefaultPageSize
	}

	if limit > MaxPageSize {
		return 0, 0, apperror.Invalidf("a page may hold at most %d entries", MaxPageSize).
			WithCode("pageSizeTooLarge", MaxPageSize)
	}

	offset, err = queryCount(c, "offset")
	if err != nil {
		return 0, 0, err
	}

	return limit, offset, nil
}

// queryCount reads an optional count, where zero is a value and not an absence.
//
// queryUint cannot: it is built on parseUint, which refuses zero on purpose
// because it reads ids, and there zero is how "not given" arrives. An offset of
// zero is what every first page sends, so a listing answered its own opening
// request with "invalid parameter(s): offset".
//
// Read at the destination's width for the same reason parseUint gives.
func queryCount(c *gofr.Context, name string) (uint, error) {
	raw := strings.TrimSpace(c.Param(name))
	if raw == "" {
		return 0, nil
	}

	v, err := strconv.ParseUint(raw, 10, strconv.IntSize)
	if err != nil {
		return 0, apperror.InvalidFields(name)
	}

	return uint(v), nil
}
