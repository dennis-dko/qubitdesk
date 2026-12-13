package service

import (
	"context"
	"strconv"

	"github.com/dennis-dko/timepulse/internal/domain/model"
	"github.com/dennis-dko/timepulse/internal/domain/repository"
	"github.com/dennis-dko/timepulse/internal/support/apperror"
)

// RequireVisible refuses a project the viewer is not allowed to know about.
//
// A not-found rather than a refusal, so a private project's existence is not
// revealed by the difference between the two status codes.
//
// A viewer id of zero means authentication is switched off, which is the local
// trial case and sees everything.
//
// Exported, and in a file of its own, because the application layer decides the
// same thing about the same projects. It had its own copy, word for word, whose
// comment observed that it took "the same reading" as this one - which is true
// and is the problem: a rule agreed upon in two places is a rule that holds
// until somebody widens one of them. There is one of it now, so widening it is
// one edit and every caller follows.
func RequireVisible(project *model.Project, viewerID uint) error {
	if viewerID == 0 || project.VisibleTo(viewerID) {
		return nil
	}

	return apperror.NotFound("project", strconv.FormatUint(uint64(project.ID), 10))
}

// RequireVisible refuses a scope that names a project the viewer may not see.
//
// An evaluation of somebody's own time is filtered to their own entries, so a
// foreign project in its scope totals nothing of anybody else's - and was let
// through for that reason by the statistics while the report beside them refused
// it. The rule is about the id rather than the total: it is something the caller
// supplies, and both evaluations answer it the same way through this one check.
//
// A scope naming no project - every project, or none - passes.
func (s ProjectScope) RequireVisible(
	ctx context.Context, projects repository.ProjectRepository, viewerID uint,
) error {
	if s.ProjectID == 0 {
		return nil
	}

	project, err := projects.GetByID(ctx, s.ProjectID)
	if err != nil {
		return err
	}

	return RequireVisible(project, viewerID)
}

// ProjectNames names the projects the entries were booked on that the viewer may
// see.
//
// One the viewer may not see is left out exactly as one that has gone is, for the
// reason RequireVisible answers not-found: whatever writes these names down - the
// statistics, an export, the calendar feed - must not tell the two apart, or the
// difference is the leak. An entry can sit on somebody else's project, because an
// edit could put hours on a colleague's private category before it checked the
// pair, and splitting the shared projects moved only the entries on those. The
// feed left such a name out while the statistics and the export wrote it, which is
// why there is one of this now.
//
// A project the store could not read is an error rather than one more name left
// out.
func ProjectNames(
	ctx context.Context, projects repository.ProjectRepository, viewerID uint, entries []*model.Timesheet,
) (map[uint]string, error) {
	names := make(map[uint]string)
	asked := make(map[uint]bool)

	for _, entry := range entries {
		if !entry.HasProject() || asked[*entry.ProjectID] {
			continue
		}

		asked[*entry.ProjectID] = true

		project, err := projects.GetByID(ctx, *entry.ProjectID)
		if apperror.KindOf(err) == apperror.KindNotFound {
			continue
		}

		if err != nil {
			return nil, err
		}

		if RequireVisible(project, viewerID) == nil {
			names[project.ID] = project.Name
		}
	}

	return names, nil
}
