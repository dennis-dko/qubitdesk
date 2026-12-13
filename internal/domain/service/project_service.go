package service

import (
	"github.com/dennis-dko/timepulse/internal/domain/model"
	"github.com/dennis-dko/timepulse/internal/support/apperror"
)

// RequireArchivable refuses to put a project into the archive unless it is
// completed: archiving an active one would hide something people are still
// booking on.
//
// Time booked against it is no reason to refuse. The rule was that open entries
// still expected edits and archiving would strand them - but an entry has no
// state any more, so "open" would mean every entry there is, and refusing to
// archive a finished project because time was booked against it is backwards:
// that is what archiving is for. The entries stay readable, and deleting a
// project still refuses while any exist.
//
// The rule alone, without the read and the write around it: those are the
// application service's, inside the owner's gate every change of a project
// passes.
func RequireArchivable(project *model.Project) error {
	if project.Status != model.ProjectStatusCompleted {
		return apperror.Conflictf("a project can only be archived once its status is %q",
			model.ProjectStatusCompleted).
			WithCode("archiveNeedsCompleted", model.ProjectStatusCompleted)
	}

	return nil
}
