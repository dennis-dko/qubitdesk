package rest

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"gofr.dev/pkg/gofr"
	"gofr.dev/pkg/gofr/container"
	gofrHTTP "gofr.dev/pkg/gofr/http"
	"gofr.dev/pkg/gofr/logging"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
)

// switchingDirectory is a directory holding the entries it was given, every
// one of them switched off where it says so.
type switchingDirectory []service.ExternalUser

func (switchingDirectory) Enabled() bool { return true }

func (d switchingDirectory) ListUsers(context.Context) ([]service.ExternalUser, error) { return d, nil }

// purgingNobody stands in for the erasure, which a run that only switches
// accounts off never reaches.
type purgingNobody struct{}

func (purgingNobody) PurgeUser(context.Context, uint) error { return nil }

// warnings keeps what was logged at WARN, which is where a run's record of
// what it changed is written.
type warnings struct {
	logging.Logger

	said []string
}

func (w *warnings) Warn(args ...any) { w.said = append(w.said, fmt.Sprint(args...)) }

// A run started from the screen writes whose access it changed into the log, as
// it writes whom it removed. The screen shows the result once, and the
// administration log records the run without naming anybody; the process log is
// where a name is still to be found once the screen is closed.
func TestADirectoryRunFromTheScreenSaysWhoseAccessItChanged(t *testing.T) {
	ctx := context.Background()
	users := memory.NewUserRepository()

	if _, err := users.Save(ctx, &model.User{
		Name: "Off", Email: "off@example.com", IsExternal: true,
	}); err != nil {
		t.Fatalf("create the account: %v", err)
	}

	sync := service.NewLDAPSyncService(
		switchingDirectory{{Email: "off@example.com", Disabled: true}},
		users, memory.NewRoleRepository(users), ownsNothing{}, purgingNobody{},
		memory.NewSessionRepository(), nil, 1, []string{model.RoleTicketAgentBase})

	logger := &warnings{Logger: logging.NewMockLogger(logging.ERROR)}
	c := &gofr.Context{
		Context:   ctx,
		Request:   gofrHTTP.NewRequest(httptest.NewRequest(http.MethodPost, "/api/v1/settings/ldap/sync", nil)),
		Container: &container.Container{Logger: logger},
	}

	if _, err := NewLDAPSyncHandler(sync, NewAuthorizer(false)).Run(c); err != nil {
		t.Fatalf("the run: %v", err)
	}

	said := `directory sync took "off@example.com" out of use: switched off in the directory`
	if !slices.Contains(logger.said, said) {
		t.Errorf("a run from the screen that took an account out of use logged %q, want %q", logger.said, said)
	}
}

// ownsNothing is an installation in which no account owns an unfinished ticket.
type ownsNothing struct{}

func (ownsNothing) CountUnfinishedOwnedBy(context.Context, uint) (int, error) { return 0, nil }
