package rest

import (
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// OutOfOfficeRequest says when an account is away, both days included, and who
// covers for it meanwhile - nobody where no substitute is named.
type OutOfOfficeRequest struct {
	Start        *Date `json:"start"`
	End          *Date `json:"end"`
	SubstituteID *uint `json:"substituteId"`
}

// period is the absence the request asks for, with a missing day as the zero
// day, which the domain refuses as the field that left it out.
func (r OutOfOfficeRequest) period() *model.OutOfOffice {
	period := &model.OutOfOffice{SubstituteID: r.SubstituteID}

	if r.Start != nil {
		period.Start = r.Start.Time
	}

	if r.End != nil {
		period.End = r.End.Time
	}

	return period
}

// OutOfOfficeResponse is an absence that still stands, and whether it has begun.
type OutOfOfficeResponse struct {
	Start          Date   `json:"start"`
	End            Date   `json:"end"`
	SubstituteID   *uint  `json:"substituteId"`
	SubstituteName string `json:"substituteName"`

	// Away says the first day has come where the account keeps its days; until
	// then the absence is planned.
	Away bool `json:"away"`
}

// outOfOfficeOf is the absence kept on an account while it stands - planned or
// under way, read where the account keeps its days - and nothing once its last
// day is over or where there is none.
func outOfOfficeOf(period *model.OutOfOffice, timezone, instanceTimezone string, now time.Time) *OutOfOfficeResponse {
	account := model.User{Timezone: timezone, OutOfOffice: period}

	standing := account.OutOfOfficeAt(now, instanceTimezone)
	if standing == nil {
		return nil
	}

	return &OutOfOfficeResponse{
		Start:          Date{Time: standing.Start},
		End:            Date{Time: standing.End},
		SubstituteID:   standing.SubstituteID,
		SubstituteName: standing.SubstituteName,
		Away:           account.AwayAt(now, instanceTimezone),
	}
}

// SubstituteResponse is an account that can cover for the caller.
type SubstituteResponse struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}
