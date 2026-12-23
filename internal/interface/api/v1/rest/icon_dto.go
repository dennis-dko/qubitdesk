package rest

import "github.com/dennis-dko/qubitdesk/internal/domain/model"

// Icon is what an entry is drawn with before its name, sent and answered alike:
// a drawing by its name and its tone, or a picture as a data URI. A request
// takes an icon away with one that says nothing, `{}`, because null cannot be
// told apart from an icon that was not sent; an answer says null for an entry
// without one.
type Icon struct {
	Name    string `json:"name,omitempty"`
	Tone    string `json:"tone,omitempty"`
	Picture string `json:"picture,omitempty"`
}

// sent is the icon a request says, or nil where it says none.
func (i *Icon) sent() *model.Icon {
	if i == nil {
		return nil
	}

	icon := model.Icon(*i)

	return &icon
}

// iconResponse is an entry's icon for an answer.
func iconResponse(icon model.Icon) *Icon {
	if icon == (model.Icon{}) {
		return nil
	}

	answer := Icon(icon)

	return &answer
}
