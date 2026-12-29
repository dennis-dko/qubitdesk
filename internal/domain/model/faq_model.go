package model

import (
	"fmt"
	"strconv"
	"time"
)

// FAQCategory is a heading of the knowledge base: a tree, each category under
// one or none. A retired one is offered for no new article and keeps the ones
// filed under it.
type FAQCategory struct {
	ID          uint
	ParentID    *uint
	Name        string
	Description string
	Icon        Icon
	Valid       bool
	// InvalidForNow tells an entry that is not Valid withdrawn for a while from one
	// withdrawn for good; see Validity.
	InvalidForNow bool
}

// FAQArticle is what the knowledge base says about one thing, and who may read
// it: the staff alone, customers who are signed in, or anybody - QubitDesk's three
// visibilities. A retired article is shown to nobody but whoever writes the
// knowledge base.
type FAQArticle struct {
	ID         uint
	CategoryID uint
	Title      string
	Body       string
	// BodyHTML is Body as somebody formatted it, in the markup richtext writes;
	// empty where words are all there is to it.
	BodyHTML   string
	Keywords   string
	Visibility FAQVisibility

	// Language is the language it is written in, or nothing for an article any
	// reader is shown whatever language they read.
	Language string

	Valid bool
	// InvalidForNow tells an entry that is not Valid withdrawn for a while from one
	// withdrawn for good; see Validity.
	InvalidForNow bool
	CreatedAt     time.Time
	UpdatedAt     time.Time

	// UpdatedBy is the account that last wrote it - an id without a key, read as a
	// name when shown, so that an account erased leaves the knowledge base as it
	// was.
	UpdatedBy *uint
}

// FAQNumber is the number an article goes by: its id, which no other article is
// ever given, written as long as an asset's number is.
func FAQNumber(id uint) string { return fmt.Sprintf("%08d", id) }

// FAQNumbered is the article a word is the number of, its leading zeros written or
// not, and whether it is a number at all - one no id reaches is none, because
// PostgreSQL refuses to compare an id with it.
func FAQNumbered(word string) (uint, bool) {
	id, err := strconv.ParseUint(word, 10, 31)

	return uint(id), err == nil
}

// FAQArticleCount is how many articles are filed under a category itself; what is
// filed below it is counted there.
type FAQArticleCount struct {
	CategoryID uint
	Articles   uint
}

// FAQSuggestion is an article suggested for what somebody writes about, by its
// name: what it says is read once it is opened.
type FAQSuggestion struct {
	ID    uint
	Title string
}

// What a word counts for where articles are suggested by the words they hold: an
// article is about the words in its title and its keywords, and only mentions
// those in its text.
const (
	FAQWordInTitle = 3
	FAQWordInText  = 1
)

// The bounds of a suggestion: how many articles are suggested at once, and how
// many words of what somebody writes about are looked for. The second is chosen
// rather than derived: a title has fewer, and a page of text says what it is about
// in its first.
const (
	MaxFAQSuggestions  = 100
	MaxSuggestionWords = 20
)

// FAQVisibility is who may read an article, one of three.
type FAQVisibility string

// Who may read an article: the staff alone, customers signed in to the portal
// as well, or anybody who opens it.
const (
	VisibilityInternal FAQVisibility = "internal"
	VisibilityExternal FAQVisibility = "external"
	VisibilityPublic   FAQVisibility = "public"
)

// FAQVisibilities are every visibility an article can have, the narrowest first.
func FAQVisibilities() []FAQVisibility {
	return []FAQVisibility{VisibilityInternal, VisibilityExternal, VisibilityPublic}
}

// MaxFAQBodyLength bounds what an article says. Chosen rather than derived: an
// article of the knowledge base is a page, not a manual.
const MaxFAQBodyLength = 100000

// MaxFAQArticlesListed is how many articles a page of them holds where nobody says
// how many, and the most one can. Chosen rather than derived: a reader who needs
// more than that at once needs better words.
const MaxFAQArticlesListed = 200
