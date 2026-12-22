package model

import "time"

// ExecPlan says when the jobs that name it run: at times of day on the
// weekdays it names, or when something happens to a ticket - QubitDesk's two kinds
// of execution plan. A retired plan runs nothing, and is kept by the jobs that
// name it rather than taken from them.
type ExecPlan struct {
	ID          uint
	Name        string
	Description string
	Valid       bool
	// InvalidForNow tells an entry that is not Valid withdrawn for a while from one
	// withdrawn for good; see Validity.
	InvalidForNow bool
	Type          ExecPlanType

	// Weekdays and Times are a time-based plan's: the days it runs on, and the
	// minutes after midnight it runs at on each, read off the wall in the
	// installation's zone.
	Weekdays []time.Weekday
	Times    []int

	// Events are an event-based plan's: what happening to a ticket runs it.
	Events []TicketEvent
}

// ExecPlanType is whether a plan runs at times or on events, named as QubitDesk
// names its two.
type ExecPlanType string

// The two kinds of plan.
const (
	PlanTimeBased  ExecPlanType = "TimeBased"
	PlanEventBased ExecPlanType = "EventBased"
)

// TicketEvent is something that happens to a ticket, under the names a help
// desk's administrators read their ticket events by.
type TicketEvent string

// The events an event-based plan can run on. TicketCustomerUpdate is a change
// of the contact or the organisation a ticket is for, together its customer.
const (
	EventTicketCreate            TicketEvent = "TicketCreate"
	EventTicketTitleUpdate       TicketEvent = "TicketTitleUpdate"
	EventTicketQueueUpdate       TicketEvent = "TicketQueueUpdate"
	EventTicketStateUpdate       TicketEvent = "TicketStateUpdate"
	EventTicketPriorityUpdate    TicketEvent = "TicketPriorityUpdate"
	EventTicketTypeUpdate        TicketEvent = "TicketTypeUpdate"
	EventTicketOwnerUpdate       TicketEvent = "TicketOwnerUpdate"
	EventTicketResponsibleUpdate TicketEvent = "TicketResponsibleUpdate"
	EventTicketCustomerUpdate    TicketEvent = "TicketCustomerUpdate"
	EventTicketLockUpdate        TicketEvent = "TicketLockUpdate"
	EventTicketPendingTimeUpdate TicketEvent = "TicketPendingTimeUpdate"
	EventArticleCreate           TicketEvent = "ArticleCreate"
)

// EventTicketPendingReminderReached is the moment a ticket waiting in a
// pending-reminder state waited for having come, and again once a day while it
// still waits. Only the application raises it, so only the notifications hear
// it: a job hears what a person did, or a job could start itself for ever.
const EventTicketPendingReminderReached TicketEvent = "TicketPendingReminderReached"

// EventTicketLockTimeout is a lock having run as long as its queue allows and
// freed itself, raised beside the lock's change so that a notification can
// tell the owner without telling them whenever a colleague unlocks the
// ticket. Only the application raises it, as it does the reminder.
const EventTicketLockTimeout TicketEvent = "TicketLockTimeout"

// The service level's warnings and overruns: a promise made to a ticket - its
// first answer, its next answer, its solution - about to run out once its
// level's warning share of the time has passed, and run out unkept. Only the
// application raises them, each once for every moment a promise falls due.
const (
	EventTicketFirstResponseWarning TicketEvent = "TicketFirstResponseWarning"
	EventTicketFirstResponseOverdue TicketEvent = "TicketFirstResponseOverdue"
	EventTicketUpdateWarning        TicketEvent = "TicketUpdateWarning"
	EventTicketUpdateOverdue        TicketEvent = "TicketUpdateOverdue"
	EventTicketSolutionWarning      TicketEvent = "TicketSolutionWarning"
	EventTicketSolutionOverdue      TicketEvent = "TicketSolutionOverdue"
)

// NotificationEvents are every event a notification can be sent on, in the
// order a form offers them: those a plan can run on, and those only the
// application raises.
func NotificationEvents() []TicketEvent {
	return append(TicketEvents(), EventTicketPendingReminderReached, EventTicketLockTimeout,
		EventTicketFirstResponseWarning, EventTicketFirstResponseOverdue, EventTicketUpdateWarning,
		EventTicketUpdateOverdue, EventTicketSolutionWarning, EventTicketSolutionOverdue)
}

// TicketEvents are every event a plan can run on, in the order a form offers
// them.
func TicketEvents() []TicketEvent {
	return []TicketEvent{
		EventTicketCreate, EventTicketTitleUpdate, EventTicketQueueUpdate, EventTicketStateUpdate,
		EventTicketPriorityUpdate, EventTicketTypeUpdate, EventTicketOwnerUpdate, EventTicketResponsibleUpdate,
		EventTicketCustomerUpdate, EventTicketLockUpdate, EventTicketPendingTimeUpdate, EventArticleCreate,
	}
}

// EventsOf are the events a change raised, read off the history lines it wrote,
// each once and in the order a form offers them. The time noted, a file added
// and a ticket's service level raise none.
func EventsOf(entries []HistoryEntry) []TicketEvent {
	raised := map[HistoryEvent]TicketEvent{
		HistoryCreated: EventTicketCreate, HistoryTitle: EventTicketTitleUpdate, HistoryQueue: EventTicketQueueUpdate,
		HistoryState: EventTicketStateUpdate, HistoryPriority: EventTicketPriorityUpdate,
		HistoryType: EventTicketTypeUpdate, HistoryOwner: EventTicketOwnerUpdate,
		HistoryResponsible: EventTicketResponsibleUpdate, HistoryContact: EventTicketCustomerUpdate,
		HistoryOrganisation: EventTicketCustomerUpdate, HistoryLock: EventTicketLockUpdate,
		HistoryPending: EventTicketPendingTimeUpdate, HistoryArticle: EventArticleCreate,
	}

	events := make([]TicketEvent, 0)

	for _, event := range TicketEvents() {
		for _, entry := range entries {
			if raised[entry.Event] == event {
				events = append(events, event)

				break
			}
		}
	}

	return events
}

// MaxPlanTimes bounds the times of day a plan runs at. Chosen rather than
// derived: every quarter of an hour is ninety-six, and a job wanted more often
// than that is a job that should not be time-based.
const MaxPlanTimes = 96
