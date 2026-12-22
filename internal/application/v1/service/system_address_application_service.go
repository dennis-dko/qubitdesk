package service

import (
	"context"
	"strings"
	"unicode"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// SystemAddressApplicationService administers the system addresses: the
// installation's own mail addresses, which queues send from and which say
// where a message written to them lands. An address is checked as it is saved
// - an address, a name that is one line of a header, a queue that is there
// and still takes tickets where it names one anew - and is refused its
// deletion while a queue sends from it, with how many, because a queue would
// otherwise go on answering from an address nobody set up.
type SystemAddressApplicationService struct {
	addresses repository.SystemAddressRepository
	queues    repository.QueueRepository
}

// NewSystemAddressApplicationService reads the queues, which an address takes
// mail into and which send from it.
func NewSystemAddressApplicationService(
	addresses repository.SystemAddressRepository,
	queues repository.QueueRepository,
) *SystemAddressApplicationService {
	return &SystemAddressApplicationService{addresses: addresses, queues: queues}
}

func (s *SystemAddressApplicationService) List(ctx context.Context) ([]*model.SystemAddress, error) {
	return s.addresses.GetAll(ctx)
}

func (s *SystemAddressApplicationService) Get(ctx context.Context, id uint) (*model.SystemAddress, error) {
	if id == 0 {
		return nil, apperror.InvalidFields("id")
	}

	return s.addresses.GetByID(ctx, id)
}

func (s *SystemAddressApplicationService) Create(
	ctx context.Context,
	cmd command.SystemAddressCommand,
) (*model.SystemAddress, error) {
	if cmd.Email == nil {
		return nil, apperror.InvalidFields("email")
	}

	address := &model.SystemAddress{Valid: true}
	if err := s.apply(ctx, address, cmd); err != nil {
		return nil, err
	}

	return s.addresses.Save(ctx, address)
}

func (s *SystemAddressApplicationService) Update(
	ctx context.Context,
	id uint,
	cmd command.SystemAddressCommand,
) (*model.SystemAddress, error) {
	if id == 0 {
		return nil, apperror.InvalidFields("id")
	}

	address, err := s.addresses.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if err := s.apply(ctx, address, cmd); err != nil {
		return nil, err
	}

	return s.addresses.Update(ctx, address)
}

func (s *SystemAddressApplicationService) Delete(ctx context.Context, id uint) error {
	if id == 0 {
		return apperror.InvalidFields("id")
	}

	address, err := s.addresses.GetByID(ctx, id)
	if err != nil {
		return err
	}

	queues, err := s.queues.CountForSystemAddress(ctx, id)
	if err != nil {
		return err
	}

	if queues > 0 {
		return apperror.Conflictf("%d team(s) send from %q; give them another address or make it invalid instead "+
			"of deleting it", queues, address.Address).WithCode("systemAddressInUse", address.Address, queues)
	}

	return s.addresses.Delete(ctx, id)
}

// apply writes what cmd says onto address and refuses the result if any of it
// is not an address. Every field is checked before anything is refused, so a
// form learns everything wrong with it at once.
func (s *SystemAddressApplicationService) apply(
	ctx context.Context,
	address *model.SystemAddress,
	cmd command.SystemAddressCommand,
) error {
	var invalid []string

	if cmd.Email != nil {
		address.Address = normalizeEmail(*cmd.Email)
	}

	if cmd.DisplayName != nil {
		address.DisplayName = strings.TrimSpace(*cmd.DisplayName)
	}

	if cmd.Comment != nil {
		address.Comment = strings.TrimSpace(*cmd.Comment)
	}

	if !applyValidity(&address.Valid, &address.InvalidForNow, cmd.Valid, cmd.Validity) {
		return apperror.InvalidFields("validity")
	}

	switch {
	case cmd.ClearQueue && cmd.QueueID != nil:
		invalid = append(invalid, "queueId")
	case cmd.ClearQueue:
		address.QueueID = nil
	case cmd.QueueID != nil:
		ok, err := s.queueTakesMail(ctx, *cmd.QueueID, address.QueueID)
		if err != nil {
			return err
		}

		if ok {
			queue := *cmd.QueueID
			address.QueueID = &queue
		} else {
			invalid = append(invalid, "queueId")
		}
	}

	if !validEmail(address.Address) || model.TooLong(address.Address, model.MaxEmailLength) {
		invalid = append(invalid, "email")
	}

	// One line of a header: a line break would end the From it is written into
	// and start a header of whoever typed it.
	if model.TooLong(address.DisplayName, model.MaxNameLength) || strings.ContainsFunc(address.DisplayName, unicode.IsControl) {
		invalid = append(invalid, "displayName")
	}

	if model.TooLong(address.Comment, model.MaxSystemAddressCommentLength) {
		invalid = append(invalid, "comment")
	}

	if len(invalid) > 0 {
		return apperror.InvalidFields(invalid...)
	}

	return nil
}

// queueTakesMail answers whether an address may take mail into a queue: one
// that is there and still takes tickets, or the one it takes mail into
// already.
func (s *SystemAddressApplicationService) queueTakesMail(ctx context.Context, id uint, current *uint) (bool, error) {
	queue, err := s.queues.GetByID(ctx, id)
	if apperror.KindOf(err) == apperror.KindNotFound {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	return queue.Valid || (current != nil && *current == id), nil
}
