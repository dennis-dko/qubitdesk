package command

import "github.com/dennis-dko/qubitdesk/internal/domain/model"

// ExecPlanCommand creates or changes an execution plan. On a change an absent
// field stays as it was; Times are minutes after midnight, read off the wall in
// the installation's zone.
type ExecPlanCommand struct {
	Name        *string
	Description *string
	Valid       *bool
	// Validity sets the validity in all three states and wins over Valid,
	// which knows two.
	Validity *model.Validity
	Type     *string
	Weekdays *[]int
	Times    *[]int
	Events   *[]string
}
