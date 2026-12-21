package service_test

import (
	"context"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// Whatever is about to replace the process holds the runs off: it hears that a
// run is under way rather than cutting it off, and no run starts while it holds
// them.
//
// A restart replaced the process wherever a run had got to. The accounts it had
// purged by then stayed purged - each purge is its own transaction - while the
// lines naming them and the record of the run are written only once a run
// returns, so a run cut off part-way left both out.
func TestWhatReplacesTheProcessHoldsTheRunsOff(t *testing.T) {
	f := newFixture(t)
	externalUser(t, f, "staying@example.com")

	directory := &gatedDirectory{
		users:   []service.ExternalUser{{Email: "staying@example.com"}},
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}

	sync := service.NewLDAPSyncService(directory, f.userRepo, f.roleRepo,
		f.owned, &recordingPurger{users: f.userRepo}, f.sessionRepo, nil, 0.9, []string{model.RoleTicketAgentBase})

	first := make(chan error, 1)

	go func() {
		_, err := sync.Sync(context.Background())
		first <- err
	}()

	<-directory.entered

	if _, held := sync.HoldOff(); held {
		t.Error("the runs were held off while one was under way")
	}

	close(directory.release)

	if err := <-first; err != nil {
		t.Fatalf("the run under way failed: %v", err)
	}

	release, held := sync.HoldOff()
	if !held {
		t.Fatal("with no run under way, the runs could not be held off")
	}

	if _, err := sync.Sync(context.Background()); !hasCode(err, "syncAlreadyRunning") {
		t.Errorf("a run started while the runs were held off answered %v, want it turned away", err)
	}

	release()

	if _, err := sync.Sync(context.Background()); err != nil {
		t.Errorf("a run once the hold was let go was refused: %v", err)
	}
}
