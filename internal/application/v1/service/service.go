package service

import (
	"math"
	"regexp"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// emailPattern is deliberately permissive. Fully validating an address by
// regex is not possible; this only rejects input that is obviously not an
// address, and delivery would be the real test.
//
// The domain may be one label. It had to have a dot in it, which reads as the
// obvious rule and is wrong on exactly the networks this application is most
// often installed on: "@local", "@intranet" and a bare host name are ordinary
// there, and the account this installation creates for itself is admin@local -
// so the screen refused to create the kind of address it had already made.
var emailPattern = regexp.MustCompile(`^[^@\s]+@[^@\s.]+(\.[^@\s]+)?$`)

func validEmail(email string) bool {
	return emailPattern.MatchString(strings.TrimSpace(email))
}

// paginate returns the requested slice window. A non-positive page or limit
// disables paging, so callers that do not care get the full list.
func paginate[T any](items []T, page, limit int) []T {
	if limit <= 0 {
		return items
	}

	if page <= 0 {
		page = 1
	}

	// Counted in pages first: a page far enough on is past the end before its
	// first entry is multiplied out to a number that has come round.
	if page-1 > len(items)/limit {
		return []T{}
	}

	start := (page - 1) * limit
	if start >= len(items) {
		return []T{}
	}

	end := min(start+limit, len(items))

	return items[start:end]
}

// lastPage is the largest number a page is asked for by: more pages than any
// listing has, and few enough that what stands before the last of them can be
// counted. A number past that came round to less than none, which SQLite answers
// with the first page and the other databases with an error of the server's.
const lastPage = math.MaxInt32

// pageAsked is how many entries a page of a listing holds, DefaultTicketPage
// where nobody says; a size or a number no page has is refused.
func pageAsked(limit, page int) (int, error) {
	if limit == 0 {
		limit = DefaultTicketPage
	}

	if limit < 0 || limit > MaxTicketPage {
		return 0, apperror.InvalidFields("limit")
	}

	if page < 0 || page > lastPage {
		return 0, apperror.InvalidFields("page")
	}

	return limit, nil
}

// missingOr answers a lookup that failed: with refused where the record is not
// there, and with the failure itself where it could not be read.
//
// Both ways a request names its caller, a session and a token, gave one answer
// for the two, and the session middleware clears the cookie of a session that is
// gone - so a database that did not answer for a moment, which a restart of its
// container is enough for, signed out everybody whose request arrived in that
// moment. A script was told its token was invalid, which sends somebody to
// replace a token that works.
func missingOr(err, refused error) error {
	if apperror.KindOf(err) == apperror.KindNotFound {
		return refused
	}

	if _, ours := apperror.Detail(err); ours {
		return err
	}

	return apperror.Internal(err)
}
