package rest

import "github.com/dennis-dko/timepulse/internal/application/v1/common"

// ProjectResponse is the wire representation of a project.
type ProjectResponse struct {
	ID          uint    `json:"id"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	StartDate   Date    `json:"startDate"`
	EndDate     *Date   `json:"endDate"`
	Status      string  `json:"status"`

	// Bookable is whether hours may be put on it, which is what the interface
	// offers a project by wherever hours are booked.
	Bookable bool `json:"bookable"`

	// OwnerID is whose project it is. There was a "private" beside it, true for a
	// personal category and false for a shared project; there is one kind now, so it
	// would always be true and would tell a reader nothing.
	OwnerID *uint `json:"ownerId"`

	// BudgetHours is how many hours the owner means to spend on it, null for none,
	// and BookedHours how many of the caller's own are booked on it.
	BudgetHours *float64 `json:"budgetHours"`
	BookedHours float64  `json:"bookedHours"`

	// Billable, HourlyRate and Currency are what its hours are charged at: the
	// rate in whole units of the currency, null where there is none yet.
	Billable   bool     `json:"billable"`
	HourlyRate *float64 `json:"hourlyRate"`
	Currency   string   `json:"currency"`

	// Version is what a change sends back to be refused, as changedMeanwhile, if
	// the project has changed since it was read.
	Version string `json:"version"`
}

// CreateProjectRequest is the payload for creating a project.
type CreateProjectRequest struct {
	Name        string   `json:"name"`
	Description *string  `json:"description"`
	StartDate   Date     `json:"startDate"`
	EndDate     *Date    `json:"endDate"`
	Status      string   `json:"status"`
	BudgetHours *float64 `json:"budgetHours"`

	// OwnerID is whose project it becomes: absent or the caller's own id for the
	// caller, or an account the caller looks after as a manager.
	OwnerID uint `json:"ownerId"`

	Billable   bool     `json:"billable"`
	HourlyRate *float64 `json:"hourlyRate"`
	Currency   string   `json:"currency"`
}

// UpdateProjectRequest is the payload for a partial update.
type UpdateProjectRequest struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	StartDate   *Date   `json:"startDate"`
	EndDate     *Date   `json:"endDate"`
	Status      *string `json:"status"`

	// BudgetHours sets the budget, and 0 takes it off; absent leaves it alone.
	BudgetHours *float64 `json:"budgetHours"`

	// HourlyRate sets the rate, and 0 takes it off; an empty Currency is the
	// default one. Absent, each is left alone.
	Billable   *bool    `json:"billable"`
	HourlyRate *float64 `json:"hourlyRate"`
	Currency   *string  `json:"currency"`

	// Version, as the project was read, makes the change conditional; see
	// ProjectResponse.Version. Left out, the change is made whatever the project
	// says now.
	Version string `json:"version"`
}

func newProjectResponse(r *common.ProjectResult) ProjectResponse {
	resp := ProjectResponse{
		ID:          r.ID,
		Name:        r.Name,
		Description: r.Description,
		StartDate:   Date{Time: r.StartDate},
		Status:      r.Status,
		Bookable:    r.Bookable,
		OwnerID:     r.OwnerID,
		BudgetHours: r.BudgetHours,
		BookedHours: r.BookedHours,
		Billable:    r.Billable,
		HourlyRate:  r.HourlyRate,
		Currency:    r.Currency,
		Version:     r.Version,
	}

	if r.EndDate != nil {
		resp.EndDate = &Date{Time: *r.EndDate}
	}

	return resp
}

func newProjectResponses(results []*common.ProjectResult) []ProjectResponse {
	out := make([]ProjectResponse, 0, len(results))
	for _, r := range results {
		out = append(out, newProjectResponse(r))
	}

	return out
}
