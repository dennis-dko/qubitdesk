package service

import (
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// applyIcon writes the icon a request sends, and leaves the entry's as it is
// where none is sent.
//
// A picture is written out again at model.IconSize. One that comes back as it
// was read is left alone: a form sends the icon it shows, and a JPEG written out
// again with every save of another field would be a little worse each time.
func applyIcon(icon, sent *model.Icon) error {
	if sent == nil || *sent == *icon {
		return nil
	}

	if !sent.Kept() {
		return apperror.InvalidFields("icon")
	}

	kept := *sent

	if kept.Picture != "" {
		picture, err := recodedPicture(kept.Picture, model.IconSize)
		if err != nil {
			return err
		}

		kept.Picture = picture
	}

	*icon = kept

	return nil
}
