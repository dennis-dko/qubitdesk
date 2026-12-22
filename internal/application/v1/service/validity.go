package service

import "github.com/dennis-dko/qubitdesk/internal/domain/model"

// applyValidity writes what a request says about an entry's validity: the
// three-state validity where one is sent, which wins, or else the older valid
// alone - which knows no withdrawal for a while, and so ends one. False for a
// validity that is none of the three, which the caller refuses as validity.
func applyValidity(valid, invalidForNow, sentValid *bool, sent *model.Validity) bool {
	switch {
	case sent != nil:
		if !sent.Known() {
			return false
		}

		*valid, *invalidForNow = sent.Columns()
	case sentValid != nil:
		*valid, *invalidForNow = *sentValid, false
	}

	return true
}
