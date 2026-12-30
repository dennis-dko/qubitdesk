package harness

import (
	"fmt"
	"net"
	"sync"
	"testing"
	"time"
)

// The blocks a test process takes its ports from: below the ports a system gives out by
// itself, which begin at 32768 on Linux and at 49152 on Windows, so that nothing on the
// machine that asks for any port is given one of them.
const (
	firstBlock  = 10000
	lastBlock   = 31000
	blockLength = 1000
)

// refusedByBrowsers is the one port of those blocks that a browser opens for nobody: it is
// among the ports of other protocols that the Fetch standard blocks, which end below the first
// block but for this one. A suite long enough to reach it lost the case whose application was
// given it.
const refusedByBrowsers = 10080

// ports are the ones this process gives out.
var ports portBlocks

// portBlocks gives out ports one after another, from blocks it has to itself.
//
// A port has to be let go before its number can be handed to a child process, and until
// the child listens on it anybody may take it. The system's own choice is no help there:
// it gives a number out again as soon as it was let go, and Windows did so to another
// process within a second, 34 times in a thousand. Suites that run beside each other took
// each other's ports that way, and an instance that loses one while GoFr asks for it ends
// without a word.
type portBlocks struct {
	mu        sync.Mutex
	next, end int

	// held are the blocks this process has, each by a listener on its first port, which
	// the system lets go of when the process ends, however it ends.
	held []net.Listener
}

// FreePort gives out a port nothing listens on, and gives it to nobody else: not to this
// process again, nor to another that runs a suite beside it.
func FreePort(t *testing.T) int {
	t.Helper()

	port, err := ports.take()
	if err != nil {
		t.Fatal(err)
	}

	return port
}

// take gives out the next port nothing listens on, from another block where one is used up.
func (b *portBlocks) take() (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	for {
		if b.next == b.end {
			if err := b.claim(); err != nil {
				return 0, err
			}
		}

		port := b.next
		b.next++

		if port != refusedByBrowsers && unused(port) {
			return port, nil
		}
	}
}

// claim takes the first block nobody has.
func (b *portBlocks) claim() error {
	for first := firstBlock; first <= lastBlock; first += blockLength {
		listener, err := net.Listen("tcp", onLoopback(first))
		if err != nil {
			continue
		}

		b.held = append(b.held, listener)
		b.next, b.end = first+1, first+blockLength

		return nil
	}

	return fmt.Errorf("every block of %d ports from %d to %d is taken", blockLength, firstBlock, lastBlock+blockLength-1)
}

// unused reports whether nothing listens on a port. Answering is asked for as well,
// because Windows lets a listener on one address stand beside one on every address.
func unused(port int) bool {
	listener, err := net.Listen("tcp", onLoopback(port))
	if err != nil {
		return false
	}

	_ = listener.Close()

	conn, err := net.DialTimeout("tcp", onLoopback(port), time.Second)
	if err != nil {
		return true
	}

	_ = conn.Close()

	return false
}

// onLoopback is a port's address on this machine alone.
func onLoopback(port int) string {
	return fmt.Sprintf("127.0.0.1:%d", port)
}
