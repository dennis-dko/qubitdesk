package command

import "github.com/dennis-dko/qubitdesk/internal/domain/model"

// FAQCategoryCommand creates or changes a category of the knowledge base. On a
// change an absent field stays as it was; ClearParent puts the category at the
// top again, which an absent ParentID cannot say.
type FAQCategoryCommand struct {
	Name        *string
	Description *string
	ParentID    *uint
	ClearParent bool
	// Icon is what the category is drawn with; the zero icon takes it away.
	Icon  *model.Icon
	Valid *bool
	// Validity sets the validity in all three states and wins over Valid,
	// which knows two.
	Validity *model.Validity
}

// FAQArticleCommand creates or changes an article of the knowledge base, its
// text in words, formatted, or both. On a change an absent field stays as it was.
type FAQArticleCommand struct {
	CategoryID *uint
	Title      *string
	Body       *string
	BodyHTML   *string
	Keywords   *string
	Visibility *string
	Language   *string
	Valid      *bool
	// Validity sets the validity in all three states and wins over Valid,
	// which knows two.
	Validity *model.Validity

	// Version is the article as the change was made to it; a change of an older one
	// is refused, and one that says none is made as it stands. See
	// common.RequireUnchanged.
	Version string
}
