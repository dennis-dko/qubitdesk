package service

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// SetOutOfOffice keeps when an account is away and who covers for it meanwhile,
// or, with period nil, that it is not away.
//
// A period runs from its first day to its last, both whole days where the
// account keeps its days, and cannot end before today there: one already over
// would be kept and mean nothing, and a typo in the year would read as saved.
// It may lie entirely ahead, which is how a holiday is entered before it starts.
//
// The substitute is an account that can stand in: one of the staff, in use, not
// the account itself, and not the built-in administrator, which is told nothing
// by any notification - named, it would be covering in name and hear none of
// it. Nothing asks whether the substitute is away too - they
// may be back sooner, and whoever chose them knows - and nothing follows a
// substitute's own substitute, because a chain nobody chose is not a choice.
//
// instanceTimezone is the installation's, for an account that keeps no zone of
// its own.
func (s *UserDomainService) SetOutOfOffice(
	ctx context.Context,
	userID uint,
	period *model.OutOfOffice,
	instanceTimezone string,
) (*model.User, error) {
	user, err := s.userRepository.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	var kept *model.OutOfOffice

	if period != nil {
		kept = &model.OutOfOffice{
			Start:        model.CalendarDay(period.Start),
			End:          model.CalendarDay(period.End),
			SubstituteID: period.SubstituteID,
		}

		if err := s.checkOutOfOffice(ctx, user, kept, time.Now(), instanceTimezone); err != nil {
			return nil, err
		}
	}

	if err := s.userRepository.SetOutOfOffice(ctx, user.ID, kept); err != nil {
		return nil, err
	}

	return s.userRepository.GetByID(ctx, user.ID)
}

func (s *UserDomainService) checkOutOfOffice(
	ctx context.Context,
	user *model.User,
	period *model.OutOfOffice,
	now time.Time,
	instanceTimezone string,
) error {
	switch {
	case period.Start.IsZero():
		return apperror.InvalidFields("start")
	case period.End.IsZero():
		return apperror.InvalidFields("end")
	case period.End.Before(period.Start):
		return apperror.Invalidf("an absence cannot end before it begins").WithCode("outOfOfficeEndsBeforeItStarts")
	case period.End.Before(user.Today(now, instanceTimezone)):
		return apperror.Invalidf("an absence cannot end before today").WithCode("outOfOfficeEndsInThePast")
	}

	if period.SubstituteID == nil {
		return nil
	}

	if *period.SubstituteID == user.ID {
		return apperror.Invalidf("an account cannot cover for itself").WithCode("substituteIsTheAccount")
	}

	// Only a new choice asks. A colleague named for an absence that still stands
	// and out of use since stays where they were named, as a retired value does,
	// so that moving the last day does not take the substitute away unasked.
	if standing := user.OutOfOfficeAt(now, instanceTimezone); standing != nil &&
		standing.SubstituteID != nil && *standing.SubstituteID == *period.SubstituteID {
		return nil
	}

	substitute, err := s.userRepository.GetByID(ctx, *period.SubstituteID)
	if apperror.KindOf(err) == apperror.KindNotFound {
		return apperror.InvalidFields("substituteId")
	}

	if err != nil {
		return err
	}

	if substitute.IsSystem {
		return apperror.Invalidf("the built-in administrator is told nothing and cannot cover").
			WithCode("substituteBuiltIn")
	}

	staff, err := s.onTheStaff(ctx, substitute)
	if err != nil {
		return err
	}

	if !staff {
		return apperror.Invalidf("%s does not work on the staff side and cannot cover", substitute.Name).
			WithCode("substituteNotStaff", substitute.Name)
	}

	if substitute.AccessAt(now) != model.AccessActive {
		return apperror.Conflictf("%s is out of use and cannot be chosen", substitute.Name).
			WithCode("accountOutOfUse", substitute.Name)
	}

	return nil
}

// Substitutes are the accounts that can cover for userID, by name: every one of
// the staff in use but the account itself and the built-in administrator -
// what SetOutOfOffice accepts.
func (s *UserDomainService) Substitutes(ctx context.Context, userID uint) ([]*model.User, error) {
	everyone, err := s.userRepository.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	substitutes := make([]*model.User, 0, len(everyone))

	for _, user := range everyone {
		if user.ID == userID || user.IsSystem || user.AccessAt(now) != model.AccessActive {
			continue
		}

		staff, err := s.onTheStaff(ctx, user)
		if err != nil {
			return nil, err
		}

		if staff {
			substitutes = append(substitutes, user)
		}
	}

	slices.SortStableFunc(substitutes, func(a, b *model.User) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})

	return substitutes, nil
}

// onTheStaff reports whether the account holds a role the agents use, whatever
// it is called - which is what makes an account one of the staff. A role that
// has gone grants nothing and is passed over.
func (s *UserDomainService) onTheStaff(ctx context.Context, user *model.User) (bool, error) {
	for _, id := range user.Roles() {
		role, err := s.roleRepository.GetByID(ctx, id)
		if apperror.KindOf(err) == apperror.KindNotFound {
			continue
		}

		if err != nil {
			return false, err
		}

		if role.ForAgents() {
			return true, nil
		}
	}

	return false, nil
}
