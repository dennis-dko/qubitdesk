package command

import "github.com/dennis-dko/qubitdesk/internal/domain/model"

// CatalogItemCommand makes a value of the general catalog or changes one.
// Making one needs Class and Name; changing leaves a nil field as it was, and
// never moves a value to another class.
type CatalogItemCommand struct {
	Class         *string
	Name          *string
	Functionality *string
	Comment       *string
	// Icon is what the value is drawn with; the zero icon takes it away.
	Icon  *model.Icon
	Valid *bool
	// Validity sets the validity in all three states and wins over Valid,
	// which knows two.
	Validity *model.Validity
}
