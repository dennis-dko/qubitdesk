package rest

import (
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// PromiseResponse is one promise of a ticket's service level and how it stands.
// Due is empty while it stands still, which leaves nothing to be off from; the
// deviations are whole minutes, less than nothing before Due.
type PromiseResponse struct {
	Promise                 model.PromiseKind  `json:"promise"`
	State                   model.PromiseState `json:"state"`
	From                    time.Time          `json:"from"`
	Due                     *time.Time         `json:"due"`
	WarnAt                  *time.Time         `json:"warnAt"`
	KeptAt                  *time.Time         `json:"keptAt"`
	DeviationMinutes        *int               `json:"deviationMinutes"`
	ServiceDeviationMinutes *int               `json:"serviceDeviationMinutes"`
}

// newPromiseResponses is a ticket's promises as they are sent, an empty list for
// a ticket promised nothing.
func newPromiseResponses(promises []model.Promise) []PromiseResponse {
	responses := make([]PromiseResponse, 0, len(promises))
	for _, promise := range promises {
		responses = append(responses, newPromiseResponse(promise))
	}

	return responses
}

func newPromiseResponse(promise model.Promise) PromiseResponse {
	response := PromiseResponse{
		Promise: promise.Kind, State: promise.State, From: promise.From,
		Due: promise.Due, WarnAt: promise.WarnAt, KeptAt: promise.KeptAt,
	}

	if promise.Due != nil {
		off, serviceOff := awayFromNone(promise.Off), awayFromNone(promise.ServiceOff)
		response.DeviationMinutes, response.ServiceDeviationMinutes = &off, &serviceOff
	}

	return response
}

// awayFromNone is a deviation in whole minutes, a begun one counted whole, so
// that a promise broken by seconds is not said to be off by nothing.
func awayFromNone(off time.Duration) int {
	minutes := int(off / time.Minute)

	switch rest := off % time.Minute; {
	case rest > 0:
		return minutes + 1
	case rest < 0:
		return minutes - 1
	default:
		return minutes
	}
}
