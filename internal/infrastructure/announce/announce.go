package announce

import (
	"slices"
	"sync"
	"time"
)

// Kind is what happened. Small and closed on purpose: this is a channel for
// things the whole installation needs to know at the moment they happen, and
// keeping the list short is what stops it becoming a second, worse API.
type Kind string

const (
	// Installing: a new version is being downloaded and checked. The application
	// is working normally and will go on working normally - nothing about this
	// phase interrupts anybody. It is said out loud because what follows it does.
	Installing Kind = "update.installing"

	// Restarting: the new version is in place and this process is about to be
	// replaced by it. Seconds, not minutes, and requests in flight will fail.
	Restarting Kind = "update.restarting"

	// Pending: the new version is in place and cannot take effect until somebody
	// restarts the application by hand. Windows, where a process cannot replace
	// itself. Nothing is interrupted, and nothing changes until that happens.
	Pending Kind = "update.pending"

	// Cancelled: an update that was announced did not happen after all - the
	// download failed its checks, or it would not run. Said because the banner
	// raised by Installing would otherwise stay up for ever, promising a restart
	// that is not coming.
	Cancelled Kind = "update.cancelled"

	// Maintenance: the installation has been taken out of service, or put back
	// into it. Everybody who may not be here while it lasts has to go back to
	// the sign-in screen, and they have to go now - the alternative is a screen
	// that looks like it is working while every request on it is refused.
	//
	// It carries nothing. What the state actually is, and what the
	// administrator wrote about it, is read from /maintenance - one of the few
	// endpoints maintenance mode deliberately keeps answering, which is what
	// lets a turned-away browser ask at all. An announcement that carried the
	// message would be a second copy of it, arriving by a different route.
	Maintenance Kind = "instance.maintenance"

	// TicketsChanged: a ticket was written - opened, changed, answered, merged
	// or deleted, by a person or by the application. It carries nothing, not
	// even which ticket: a page showing tickets asks again what it shows, as
	// its reader, so that it tells nobody of a ticket they may not see. Only a
	// connection whose account reads tickets is told, and nothing of it is kept
	// for a connection made later - see Tell.
	TicketsChanged Kind = "tickets.changed"
)

// Announcement is one thing worth interrupting somebody for.
type Announcement struct {
	Kind Kind `json:"kind"`

	// Version being installed, where there is one. Shown, so nobody has to take
	// the application's word for what is happening to it.
	Version string `json:"version,omitempty"`

	// At is when it was said, so a browser that has been away can tell an
	// announcement it already acted on from a new one.
	At time.Time `json:"at"`
}

// Hub holds the open connections and writes to all of them.
//
// Safe for concurrent use: announcements come from a request handler and
// subscriptions from every other request handler.
type Hub struct {
	mu sync.Mutex

	// subscribers, by a number that only has to be unique.
	subscribers map[int]chan Announcement
	next        int

	// closed is set when the process is shutting down, so no new stream is
	// handed out that would have to be waited for.
	closed bool

	// standing is what has been said and is still worth saying, in the order it
	// was said, handed to anybody who connects afterwards. A browser that opened
	// its connection one second after the announcement would otherwise never
	// hear it - and reconnecting is exactly what every browser does when the
	// restart drops the connection.
	//
	// At most two: the last thing said about the update, and the last thing said
	// about maintenance. Publish keeps them apart and says why.
	standing []Announcement
}

// New creates an empty hub.
func New() *Hub {
	return &Hub{subscribers: map[int]chan Announcement{}}
}

// Subscribe opens a stream. The returned function closes it and must be called.
func (h *Hub) Subscribe() (<-chan Announcement, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.closed {
		// Already shutting down. A closed channel rather than a live one, so the
		// handler that asked for it returns at once instead of waiting for a
		// process that is on its way out.
		empty := make(chan Announcement)
		close(empty)

		return empty, func() {}
	}

	h.next++
	id := h.next

	// Buffered, so Publish never waits on a browser. Four is generous for a
	// channel that carries one kind of message a few times a year.
	stream := make(chan Announcement, 4)

	// Never more than the buffer holds: one about the update, one about
	// maintenance.
	for _, said := range h.standing {
		stream <- said
	}

	h.subscribers[id] = stream

	return stream, func() {
		h.mu.Lock()
		defer h.mu.Unlock()

		if existing, ok := h.subscribers[id]; ok {
			delete(h.subscribers, id)
			close(existing)
		}
	}
}

// Publish says something to everybody connected, and remembers it for whoever
// connects next.
//
// What it remembers is the last thing said about each of the two things this
// channel carries, and not simply the last thing said. With one memory for
// both, saving the maintenance card while an image was being pulled replaced
// "the application is restarting" with a notice that carries nothing: a screen
// that connected or reconnected in the minutes the pull still had to run was
// neither warned nor reloaded when the new version answered, because a screen
// reloads when the last update notice it heard was the restart.
//
// A Cancelled is the one thing it does not remember: what that takes back is
// what was being remembered about the update, so it leaves nothing about it.
// Decided here, under the lock the announcement goes out under, because it was
// the caller's second step once - Publish, then Forget - and nothing made the
// two one. Between them the hub held the retraction itself, and a screen
// connecting in that moment was told that an update it had never heard of had
// not been installed.
//
// Never blocks. A browser whose buffer is full is one that has stopped reading -
// a laptop that was shut, a connection that died without saying so - and holding
// up an update for it would be holding up the update for everybody.
func (h *Hub) Publish(kind Kind, version string) {
	announcement := Announcement{Kind: kind, Version: version, At: time.Now().UTC()}

	h.mu.Lock()
	defer h.mu.Unlock()

	h.standing = slices.DeleteFunc(h.standing, func(said Announcement) bool {
		return (said.Kind == Maintenance) == (kind == Maintenance)
	})

	if kind != Cancelled {
		h.standing = append(h.standing, announcement)
	}

	for _, stream := range h.subscribers {
		select {
		case stream <- announcement:
		default:
		}
	}
}

// Tell sends an announcement to every connection open now and keeps nothing
// of it: what it says is true of the moment it is said and of no later one,
// so a connection made afterwards has nothing to be told - and keeping it
// would put it where the update's announcement is kept, in its place. Never
// blocks, for the reason Publish gives.
func (h *Hub) Tell(kind Kind) {
	announcement := Announcement{Kind: kind, At: time.Now().UTC()}

	h.mu.Lock()
	defer h.mu.Unlock()

	for _, stream := range h.subscribers {
		select {
		case stream <- announcement:
		default:
		}
	}
}

// Last is what a connection made now would be told about an update, if
// anything.
func (h *Hub) Last() (Announcement, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()

	for _, said := range h.standing {
		if said.Kind != Maintenance {
			return said, true
		}
	}

	return Announcement{}, false
}

// Subscribers is how many connections are open. For tests; nothing in the
// application behaves differently by it.
func (h *Hub) Subscribers() int {
	h.mu.Lock()
	defer h.mu.Unlock()

	return len(h.subscribers)
}

// Close ends every open stream, so a shutdown is not held up by connections that
// were never going to end on their own.
//
// This is the cost of the whole arrangement, and it has to be paid explicitly.
// Every other request finishes by itself, which is what lets an HTTP server drain
// before exiting; these do not, by design. Without this a graceful shutdown waits
// out its whole timeout on connections that are behaving exactly as intended, and
// on the restart path that timeout is added to the time the application is down.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.closed {
		return
	}

	h.closed = true

	for id, stream := range h.subscribers {
		delete(h.subscribers, id)
		close(stream)
	}
}
