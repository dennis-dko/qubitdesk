package model

import "time"

// PromiseKind is which of a service level's promises one is.
type PromiseKind string

const (
	// PromiseFirstResponse is the first answer the customer sees.
	PromiseFirstResponse PromiseKind = "firstResponse"

	// PromiseUpdate is the next answer, promised anew with every one given.
	PromiseUpdate PromiseKind = "update"

	// PromiseSolution is the ticket finished.
	PromiseSolution PromiseKind = "solution"
)

// PromiseState is how a promise stands.
type PromiseState string

const (
	// PromiseRunning is owed, and its moment is still to come.
	PromiseRunning PromiseState = "running"

	// PromiseWarned is owed, and the agents around the ticket have been due a
	// warning that it is about to run out.
	PromiseWarned PromiseState = "warned"

	// PromiseSuspended is owed by no moment for now: the time stands still while
	// the ticket waits.
	PromiseSuspended PromiseState = "suspended"

	// PromiseKept was met by its moment.
	PromiseKept PromiseState = "kept"

	// PromiseBroken was not met by its moment, whether it was met later or is
	// owed to this day.
	PromiseBroken PromiseState = "broken"
)

// Promise is one promise a service level makes a ticket: the moments it is
// counted by, and - worked out by At - how it stands.
type Promise struct {
	Kind PromiseKind

	// From is the moment its time is counted from, and Due the one it runs out
	// at; nil while it stands still.
	From time.Time
	Due  *time.Time

	// WarnAt is when it is warned of, nil where the level warns of nothing, and
	// KeptAt when it was met, in time or not, nil while it is owed.
	WarnAt *time.Time
	KeptAt *time.Time

	State PromiseState

	// Off is how far from Due it was met or, while it is owed, how far from it
	// the present is: less than nothing before Due. ServiceOff is the same in
	// the service level's own hours.
	Off        time.Duration
	ServiceOff time.Duration
}

// At is the promise as it stands at now. serviceTime counts what passes between
// two moments in the service level's hours.
func (p Promise) At(now time.Time, serviceTime func(from, to time.Time) time.Duration) Promise {
	if p.Due == nil {
		p.State = PromiseSuspended

		return p
	}

	met := now
	if p.KeptAt != nil {
		met = *p.KeptAt
	}

	p.Off, p.ServiceOff = met.Sub(*p.Due), serviceTime(*p.Due, met)

	switch {
	case met.After(*p.Due):
		p.State = PromiseBroken
	case p.KeptAt != nil:
		p.State = PromiseKept
	case p.WarnAt != nil && !now.Before(*p.WarnAt):
		p.State = PromiseWarned
	default:
		p.State = PromiseRunning
	}

	return p
}
