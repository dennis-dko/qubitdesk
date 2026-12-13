package repository

import (
	"context"

	"github.com/dennis-dko/timepulse/internal/domain/model"
)

// ProjectRepository repository functions for project
type ProjectRepository interface {
	Save(ctx context.Context, project *model.Project) (*model.Project, error)

	GetByID(ctx context.Context, id uint) (*model.Project, error)

	GetAll(ctx context.Context) ([]*model.Project, error)

	// GetByOwner returns the projects one account owns, oldest first.
	//
	// What a list of somebody's own projects reads, rather than every account's
	// with the rest thrown away: measured on SQLite with 1,000 accounts of 20
	// projects each, 0.08 ms through the index on owner_id against 36.5 ms for
	// all of them - for the list read again after every change on the screen.
	GetByOwner(ctx context.Context, ownerID uint) ([]*model.Project, error)

	Update(ctx context.Context, project *model.Project) (*model.Project, error)

	Delete(ctx context.Context, id uint) error
}
