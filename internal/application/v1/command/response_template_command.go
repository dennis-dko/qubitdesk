package command

import "github.com/dennis-dko/qubitdesk/internal/domain/model"

// ResponseTemplateCommand creates or changes a text module. On a change an
// absent field stays as it was; ClearQueue offers the template in every queue
// again, which an absent QueueID cannot say.
type ResponseTemplateCommand struct {
	Name       *string
	Subject    *string
	Body       *string
	BodyHTML   *string
	Comment    *string
	QueueID    *uint
	ClearQueue bool
	Valid      *bool
	// Validity sets the validity in all three states and wins over Valid,
	// which knows two.
	Validity *model.Validity
}
