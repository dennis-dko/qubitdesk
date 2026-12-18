package logsink

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// A query of the log does not hold up the lines being written into it.
//
// The pipes Capture puts in front of the process's output are drained by two
// goroutines, and each line they read is stored under the sink's lock. Query
// held that lock for its whole scan - the copy of the ring, a lowercased copy of
// every message for a search, the sort - and a writer waiting on a read lock
// also holds back every reader behind it, so both goroutines stopped draining.
// Once the pipe's buffer was full, every write to standard output blocked, and
// with it every request that logs. The lines that make the scan slow can be
// forced from outside: the framework logs every request with its URI, and the
// ring keeps eight kilobytes of each. Measured with the ring full of those and a
// search, a query held the lock for 114 ms and a line waited 113 ms of it.
//
// The round in the middle is measured rather than the slowest, because a scan
// under the lock makes the line wait in every round and a stall makes it wait in
// one. On a machine running the whole tree at once a line waited 206 ms in one
// of twenty rounds, of a query that took 354 ms: a thread the system did not
// run, not a lock the query kept.
func TestALogQueryDoesNotHoldUpTheLinesBeingWritten(t *testing.T) {
	s := New(DefaultCapacity)
	long := strings.Repeat("a", maxKeptBytes)

	for i := range DefaultCapacity {
		s.Append(Record{Time: time.Now(), Level: "INFO", Message: long + string(rune('A'+i%26))})
	}

	const rounds = 20

	waits := make([]time.Duration, 0, rounds)
	queries := make([]time.Duration, 0, rounds)

	// Repeated, so that some writes arrive while a query is under way rather than
	// before it has begun.
	for range rounds {
		started := make(chan struct{})
		took := make(chan time.Duration)

		go func() {
			close(started)

			begin := time.Now()
			s.Query(Query{Search: "nowhere", Limit: 300})
			took <- time.Since(begin)
		}()

		<-started
		time.Sleep(100 * time.Microsecond)

		begin := time.Now()
		s.Append(Record{Time: time.Now(), Level: "INFO", Message: "written meanwhile"})

		waits = append(waits, time.Since(begin))
		queries = append(queries, <-took)
	}

	slices.Sort(waits)
	slices.Sort(queries)

	wait, query := waits[rounds/2], queries[rounds/2]

	t.Logf("a line waited %v in the middle round and %v at most, during queries of %v and %v at most",
		wait, waits[rounds-1], query, queries[rounds-1])

	if wait > query/4 {
		t.Errorf("a line waited %v for a query of %v in the middle of %d rounds; the query held the "+
			"lock for its scan rather than for its copy", wait, query, rounds)
	}
}
