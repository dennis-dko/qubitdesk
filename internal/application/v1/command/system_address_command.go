package command

import "github.com/dennis-dko/qubitdesk/internal/domain/model"

// SystemAddressCommand creates a system address or changes one. Creating needs
// Email, the address itself; changing leaves a nil field as it was.
//
// The queue a message to the address lands in is the one field that has to be
// emptiable, so its third state is said out loud: ClearQueue leaves such a
// message to the mailbox that fetched it, and a nil QueueID means only that
// the request said nothing about it.
type SystemAddressCommand struct {
	Email       *string
	DisplayName *string
	QueueID     *uint
	ClearQueue  bool
	Comment     *string
	Valid       *bool
	// Validity sets the validity in all three states and wins over Valid,
	// which knows two.
	Validity *model.Validity
}
