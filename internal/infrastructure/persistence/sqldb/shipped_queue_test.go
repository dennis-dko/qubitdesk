package sqldb_test

import (
	"context"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// A new installation has the teams a help desk ships: the Service Desk, which
// customers open tickets in from the portal, Monitoring under it and Junk. The
// Service Desk's ticket role works in the first two by their own access, Junk is
// reached only by the roles reaching every team, and only the Service Desk is
// offered in the portal.
func TestANewInstallationHasTheHelpDesksTeams(t *testing.T) {
	ctx := context.Background()
	db := newTestDBWithKeys(t)

	queues, err := sqldb.NewQueueRepository(db, sqldb.DialectSQLite).GetAll(ctx)
	if err != nil {
		t.Fatal(err)
	}

	byName := map[string]*model.Queue{}
	for _, queue := range queues {
		byName[queue.Name] = queue
	}

	desk, monitoring, junk := byName["Service Desk"], byName["Monitoring"], byName["Junk"]
	if desk == nil || monitoring == nil || junk == nil || len(queues) != 3 {
		t.Fatalf("a new installation has the teams %v; want Service Desk, Monitoring and Junk", byName)
	}

	if monitoring.ParentID == nil || *monitoring.ParentID != desk.ID || junk.ParentID != nil {
		t.Errorf("Monitoring is under %v and Junk under %v; want Monitoring under the Service Desk and Junk on its own",
			monitoring.ParentID, junk.ParentID)
	}

	if !desk.Portal || monitoring.Portal || junk.Portal {
		t.Errorf("the portal offers Service Desk %v, Monitoring %v, Junk %v; want the Service Desk alone",
			desk.Portal, monitoring.Portal, junk.Portal)
	}

	deskRole, err := sqldb.NewRoleRepository(db, sqldb.DialectSQLite).GetByName(ctx, model.RoleTicketAgentServiceDesk)
	if err != nil {
		t.Fatal(err)
	}

	for _, queue := range []*model.Queue{desk, monitoring} {
		if len(queue.Access) != 1 || queue.Access[0] != (model.QueueAccess{RoleID: deskRole.ID, Level: model.AccessWrite}) {
			t.Errorf("%s is reached by %+v; want the Service Desk's ticket role working in it", queue.Name, queue.Access)
		}
	}

	if len(junk.Access) != 0 {
		t.Errorf("Junk is reached by %+v of its own; want only the roles reaching every team", junk.Access)
	}
}
