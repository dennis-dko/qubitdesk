package service

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// QueueService administers the queues tickets are sorted to, and answers which
// of them a caller reaches.
type QueueService interface {
	ListQueues(ctx context.Context, caller *Principal) ([]*model.Queue, error)
	GetQueue(ctx context.Context, caller *Principal, id uint) (*model.Queue, error)
	CreateQueue(ctx context.Context, cmd command.QueueCommand) (*model.Queue, error)
	UpdateQueue(ctx context.Context, id uint, cmd command.QueueCommand) (*model.Queue, error)
	DeleteQueue(ctx context.Context, id uint) error
}

// QueueApplicationService is the QueueService the application runs with.
//
// A caller holding queues:write reaches every queue and sees who else does;
// anybody else sees the queues their role reaches and nothing of the others - not
// refused, not there, because the difference between the two is itself what the
// caller may not learn. What a caller is shown of a queue's access is the line
// that is theirs.
type QueueApplicationService struct {
	queues    repository.QueueRepository
	roles     repository.RoleRepository
	levels    repository.ServiceLevelRepository
	templates repository.ResponseTemplateRepository
	addresses repository.SystemAddressRepository
}

// NewQueueApplicationService needs the roles, to refuse access for one that
// does not exist, and the service levels, to refuse one a queue cannot start
// its tickets with.
func NewQueueApplicationService(
	queues repository.QueueRepository,
	roles repository.RoleRepository,
	levels repository.ServiceLevelRepository,
) *QueueApplicationService {
	return &QueueApplicationService{queues: queues, roles: roles, levels: levels}
}

// WithTemplates attaches the text modules, so that a queue a template is
// offered in alone is not deleted from under it. Optional: without it a queue is
// deleted whatever templates name it.
func (s *QueueApplicationService) WithTemplates(templates repository.ResponseTemplateRepository) *QueueApplicationService {
	s.templates = templates

	return s
}

// WithSystemAddresses attaches the system addresses, so that a queue sends
// from one that is there and still offered, and a queue an address takes mail
// into is not deleted from under it. Optional: without it a queue sends from
// no address of its own and names none.
func (s *QueueApplicationService) WithSystemAddresses(
	addresses repository.SystemAddressRepository,
) *QueueApplicationService {
	s.addresses = addresses

	return s
}

var _ QueueService = (*QueueApplicationService)(nil)

// Reach is how far a caller reaches into a queue: the furthest any of its roles
// reaches, so a role that reads it and one that works in it work in it
// together - each through the queue's own access, or through reaching every
// queue.
func Reach(caller *Principal, queue *model.Queue) (model.AccessLevel, bool) {
	if caller.Can(model.PermQueueWrite) {
		return model.AccessWrite, true
	}

	var reach furthestReach

	for _, role := range caller.heldRoles() {
		reach.add(role.AllTeams)
	}

	for _, entry := range queue.Access {
		if caller.holdsRole(entry.RoleID) {
			reach.add(entry.Level)
		}
	}

	return reach.level, reach.reached
}

func (s *QueueApplicationService) ListQueues(ctx context.Context, caller *Principal) ([]*model.Queue, error) {
	all, err := s.queues.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	seen := make([]*model.Queue, 0, len(all))

	for _, queue := range all {
		if visible, ok := asSeenBy(caller, queue); ok {
			seen = append(seen, visible)
		}
	}

	return seen, nil
}

func (s *QueueApplicationService) GetQueue(ctx context.Context, caller *Principal, id uint) (*model.Queue, error) {
	if id == 0 {
		return nil, apperror.InvalidFields("id")
	}

	queue, err := s.queues.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	visible, ok := asSeenBy(caller, queue)
	if !ok {
		return nil, apperror.NotFound("queue", strconv.FormatUint(uint64(id), 10))
	}

	return visible, nil
}

func (s *QueueApplicationService) CreateQueue(ctx context.Context, cmd command.QueueCommand) (*model.Queue, error) {
	if cmd.Name == nil {
		return nil, apperror.InvalidFields("name")
	}

	queue := &model.Queue{FollowUp: model.FollowUpReopen, Valid: true}
	if err := s.apply(ctx, queue, cmd); err != nil {
		return nil, err
	}

	return s.queues.Save(ctx, queue)
}

func (s *QueueApplicationService) UpdateQueue(ctx context.Context, id uint, cmd command.QueueCommand) (*model.Queue, error) {
	if id == 0 {
		return nil, apperror.InvalidFields("id")
	}

	queue, err := s.queues.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if err := s.apply(ctx, queue, cmd); err != nil {
		return nil, err
	}

	return s.queues.Update(ctx, queue)
}

// DeleteQueue removes a queue that holds no tickets and no other queue. A queue
// that holds tickets is made invalid instead - its tickets keep it, and nothing
// new goes in - and the refusal says how many it holds, because that number is
// the only moment anybody learns it.
func (s *QueueApplicationService) DeleteQueue(ctx context.Context, id uint) error {
	if id == 0 {
		return apperror.InvalidFields("id")
	}

	queue, err := s.queues.GetByID(ctx, id)
	if err != nil {
		return err
	}

	tickets, err := s.queues.CountTickets(ctx, id)
	if err != nil {
		return err
	}

	if tickets > 0 {
		return apperror.Conflictf("%d ticket(s) are in the team %q; make it invalid instead of deleting it",
			tickets, queue.Name).WithCode("queueInUse", queue.Name, tickets)
	}

	children, err := s.queues.CountChildren(ctx, id)
	if err != nil {
		return err
	}

	if children > 0 {
		return apperror.Conflictf("%d team(s) sit under %q; move or delete them first", children, queue.Name).
			WithCode("queueHasChildren", queue.Name, children)
	}

	if s.addresses != nil {
		addresses, err := s.addresses.CountForQueue(ctx, id)
		if err != nil {
			return err
		}

		if addresses > 0 {
			return apperror.Conflictf("%d system address(es) take mail into the team %q; give them another "+
				"team or none first", addresses, queue.Name).WithCode("queueHasSystemAddresses", queue.Name, addresses)
		}
	}

	if s.templates != nil {
		templates, err := s.templates.CountForQueue(ctx, id)
		if err != nil {
			return err
		}

		if templates > 0 {
			return apperror.Conflictf("%d text module(s) are offered in the team %q alone; give them another "+
				"team or delete them first", templates, queue.Name).WithCode("queueHasTemplates", queue.Name, templates)
		}
	}

	return s.queues.Delete(ctx, id)
}

// levelOffered answers whether a queue may start its tickets with a service
// level: one that is there and still offered, or the one it starts them with
// already.
func (s *QueueApplicationService) levelOffered(ctx context.Context, id uint, current *uint) (bool, error) {
	level, err := s.levels.GetByID(ctx, id)
	if apperror.KindOf(err) == apperror.KindNotFound {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	return level.Valid || (current != nil && *current == id), nil
}

// addressOffered answers whether a queue may send from a system address: one
// that is there and still offered, or the one it sends from already.
func (s *QueueApplicationService) addressOffered(ctx context.Context, id uint, current *uint) (bool, error) {
	if s.addresses == nil {
		return false, nil
	}

	address, err := s.addresses.GetByID(ctx, id)
	if apperror.KindOf(err) == apperror.KindNotFound {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	return address.Valid || (current != nil && *current == id), nil
}

// apply writes what cmd says onto queue and refuses the result if any of it is
// not a queue. Every field is checked before anything is refused, so a form
// learns everything wrong with it at once; only a parent that would put the
// queue under itself is a refusal of its own, because it is about the tree
// rather than a field.
func (s *QueueApplicationService) apply(ctx context.Context, queue *model.Queue, cmd command.QueueCommand) error {
	var invalid []string

	if cmd.Name != nil {
		queue.Name = strings.TrimSpace(*cmd.Name)
	}

	if cmd.Description != nil {
		queue.Description = strings.TrimSpace(*cmd.Description)
	}

	if cmd.FollowUp != nil {
		queue.FollowUp = model.FollowUp(strings.TrimSpace(*cmd.FollowUp))
	}

	if cmd.FollowUpLock != nil {
		queue.FollowUpLock = *cmd.FollowUpLock
	}

	if cmd.UnlockMinutes != nil {
		queue.UnlockMinutes = *cmd.UnlockMinutes
	}

	if !applyValidity(&queue.Valid, &queue.InvalidForNow, cmd.Valid, cmd.Validity) {
		return apperror.InvalidFields("validity")
	}

	if cmd.Portal != nil {
		queue.Portal = *cmd.Portal
	}

	switch {
	case cmd.ClearServiceLevel && cmd.ServiceLevelID != nil:
		invalid = append(invalid, "serviceLevelId")
	case cmd.ClearServiceLevel:
		queue.ServiceLevelID = nil
	case cmd.ServiceLevelID != nil:
		ok, err := s.levelOffered(ctx, *cmd.ServiceLevelID, queue.ServiceLevelID)
		if err != nil {
			return err
		}

		if ok {
			level := *cmd.ServiceLevelID
			queue.ServiceLevelID = &level
		} else {
			invalid = append(invalid, "serviceLevelId")
		}
	}

	switch {
	case cmd.ClearSystemAddress && cmd.SystemAddressID != nil:
		invalid = append(invalid, "systemAddressId")
	case cmd.ClearSystemAddress:
		queue.SystemAddressID = nil
	case cmd.SystemAddressID != nil:
		ok, err := s.addressOffered(ctx, *cmd.SystemAddressID, queue.SystemAddressID)
		if err != nil {
			return err
		}

		if ok {
			address := *cmd.SystemAddressID
			queue.SystemAddressID = &address
		} else {
			invalid = append(invalid, "systemAddressId")
		}
	}

	switch {
	case cmd.ClearParent && cmd.ParentID != nil:
		invalid = append(invalid, "parentId")
	case cmd.ClearParent:
		queue.ParentID = nil
	case cmd.ParentID != nil:
		parent := *cmd.ParentID
		queue.ParentID = &parent
	}

	if queue.Name == "" || model.TooLong(queue.Name, model.MaxNameLength) {
		invalid = append(invalid, "name")
	}

	if model.TooLong(queue.Description, model.MaxDescriptionLength) {
		invalid = append(invalid, "description")
	}

	signature, refused := readText("signature", cmd.Signature, cmd.SignatureHTML, model.MaxSignatureLength)
	signature.into(&queue.Signature, &queue.SignatureHTML)
	invalid = append(invalid, refused...)

	receipt, refused := readText("autoReply", cmd.AutoReply, cmd.AutoReplyHTML, model.MaxAutoReplyLength)
	receipt.into(&queue.AutoReply, &queue.AutoReplyHTML)
	invalid = append(invalid, refused...)

	rejection, refused := readText("followUpRejection", cmd.FollowUpRejection, cmd.FollowUpRejectionHTML,
		model.MaxRejectionLength)
	rejection.into(&queue.FollowUpRejection, &queue.FollowUpRejectionHTML)
	invalid = append(invalid, refused...)

	if !slices.Contains(model.FollowUps(), queue.FollowUp) {
		invalid = append(invalid, "followUp")
	}

	if queue.UnlockMinutes < 0 || queue.UnlockMinutes > model.MaxUnlockMinutes {
		invalid = append(invalid, "unlockMinutes")
	}

	if cmd.Access != nil {
		access, ok, err := s.access(ctx, *cmd.Access)
		if err != nil {
			return err
		}

		if ok {
			queue.Access = access
		} else {
			invalid = append(invalid, "access")
		}
	}

	if len(invalid) > 0 {
		return apperror.InvalidFields(invalid...)
	}

	if err := applyIcon(&queue.Icon, cmd.Icon); err != nil {
		return err
	}

	return s.placeable(ctx, queue)
}

// access turns what a request says about roles into a queue's access, and says
// whether it can be stored: every role there, every level one the code knows,
// and no role twice.
func (s *QueueApplicationService) access(
	ctx context.Context,
	entries []command.QueueAccessCommand,
) ([]model.QueueAccess, bool, error) {
	access := make([]model.QueueAccess, 0, len(entries))

	for _, entry := range entries {
		level := model.AccessLevel(strings.TrimSpace(entry.Level))

		if entry.RoleID == 0 || !slices.Contains(model.AccessLevels(), level) ||
			slices.ContainsFunc(access, func(given model.QueueAccess) bool { return given.RoleID == entry.RoleID }) {
			return nil, false, nil
		}

		if _, err := s.roles.GetByID(ctx, entry.RoleID); err != nil {
			if apperror.KindOf(err) == apperror.KindNotFound {
				return nil, false, nil
			}

			return nil, false, err
		}

		access = append(access, model.QueueAccess{RoleID: entry.RoleID, Level: level})
	}

	return access, true, nil
}

// placeable refuses a parent that is not there, and one that would put the queue
// under itself: walking up from the parent must end at the top without passing
// the queue.
//
// The walk also stops at a queue it has already passed. The API never stores a
// loop, but a tree broken by hand in the database would otherwise turn this
// request into one that never ends - measured, by a test that left one behind.
func (s *QueueApplicationService) placeable(ctx context.Context, queue *model.Queue) error {
	passed := map[uint]bool{}

	for at := queue.ParentID; at != nil; {
		if (queue.ID != 0 && *at == queue.ID) || passed[*at] {
			return apperror.Invalidf("%q cannot sit under itself or under a team below it", queue.Name).
				WithCode("queueUnderItself", queue.Name)
		}

		passed[*at] = true

		parent, err := s.queues.GetByID(ctx, *at)
		if err != nil {
			if apperror.KindOf(err) == apperror.KindNotFound {
				return apperror.InvalidFields("parentId")
			}

			return err
		}

		at = parent.ParentID
	}

	return nil
}

// asSeenBy is the queue as a caller is shown it, and whether they are shown it
// at all: everything to whoever holds queues:write, the lines of its access that
// name the caller's own roles to anybody it reaches, and nothing to the rest.
func asSeenBy(caller *Principal, queue *model.Queue) (*model.Queue, bool) {
	if caller.Can(model.PermQueueWrite) {
		return queue, true
	}

	if _, reached := Reach(caller, queue); !reached {
		return nil, false
	}

	visible := *queue
	visible.Access = nil

	for _, entry := range queue.Access {
		if caller.holdsRole(entry.RoleID) {
			visible.Access = append(visible.Access, entry)
		}
	}

	return &visible, true
}
