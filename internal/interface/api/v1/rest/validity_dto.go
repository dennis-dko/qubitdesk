package rest

import "github.com/dennis-dko/qubitdesk/internal/domain/model"

// ValidityRequest is what a request may say about an entry's validity in all
// three states - valid, invalid, invalid-temporarily - embedded in every
// request beside the older valid, which knows two and which it wins over. A
// value that is none of the three is refused where the entry is checked.
type ValidityRequest struct {
	Validity *string `json:"validity"`
}

// validity is the validity the request sends, as a command takes it.
func (r ValidityRequest) validity() *model.Validity {
	if r.Validity == nil {
		return nil
	}

	validity := model.Validity(*r.Validity)

	return &validity
}

// ValidityResponse is an entry's validity in all three states, embedded in
// every answer that says valid as well.
type ValidityResponse struct {
	Validity model.Validity `json:"validity"`
}

// validityResponse is the validity an entry's two columns say, for an answer.
func validityResponse(valid, invalidForNow bool) ValidityResponse {
	return ValidityResponse{Validity: model.ValidityOf(valid, invalidForNow)}
}
