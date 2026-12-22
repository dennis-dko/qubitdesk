package service_test

import (
	"context"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// An entry is valid, invalid, or invalid for a while - withdrawn as invalid is,
// and expected back. The three-state validity wins over the older valid where
// both are sent; valid alone knows no withdrawal for a while and ends one; a
// validity that is none of the three is refused as validity.
func TestAnEntryIsValidInvalidOrInvalidForAWhile(t *testing.T) {
	ctx := context.Background()
	f := newCatalogFixture()

	forNow := model.ValidityInvalidForNow

	kind, err := f.catalog.CreateType(ctx, command.TicketTypeCommand{
		Name: ptr("Change request"), Valid: ptr(true), Validity: &forNow,
	})
	if err != nil || kind.Valid || !kind.InvalidForNow {
		t.Fatalf("a type made invalid for a while answered %+v, %v", kind, err)
	}

	back, err := f.catalog.UpdateType(ctx, kind.ID, command.TicketTypeCommand{Valid: ptr(true)})
	if err != nil || !back.Valid || back.InvalidForNow {
		t.Fatalf("making it valid again answered %+v, %v", back, err)
	}

	if _, err := f.catalog.UpdateType(ctx, kind.ID, command.TicketTypeCommand{Validity: &forNow}); err != nil {
		t.Fatal(err)
	}

	withdrawn, err := f.catalog.UpdateType(ctx, kind.ID, command.TicketTypeCommand{Valid: ptr(false)})
	if err != nil || withdrawn.Valid || withdrawn.InvalidForNow {
		t.Fatalf("valid sent alone as false answered %+v, %v; want it invalid, for good", withdrawn, err)
	}

	paused := model.Validity("paused")

	_, err = f.catalog.UpdateType(ctx, kind.ID, command.TicketTypeCommand{Validity: &paused})
	invalidFields(t, err, "validity")
}
