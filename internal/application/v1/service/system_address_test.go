package service_test

import (
	"context"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
)

// A system address is checked as it is saved: an address, kept in small
// letters and nobody else's; a name that stays one line of a header, because a
// line break in it would start a header of whoever typed it; a comment within
// its column; and a queue that is there and still takes tickets where it names
// one anew. Taking the queue away is said, not sent as nothing. An address a
// queue sends from is not deleted, and once no queue does, it is.
func TestASystemAddressIsCheckedAsItIsSaved(t *testing.T) {
	ctx := context.Background()

	queues := memory.NewQueueRepository()
	addresses := service.NewSystemAddressApplicationService(memory.NewSystemAddressRepository(), queues)

	desk, err := queues.Save(ctx, &model.Queue{Name: "Desk", FollowUp: model.FollowUpReopen, Valid: true})
	if err != nil {
		t.Fatal(err)
	}

	retired, err := queues.Save(ctx, &model.Queue{Name: "Old", FollowUp: model.FollowUpReopen})
	if err != nil {
		t.Fatal(err)
	}

	support, err := addresses.Create(ctx, command.SystemAddressCommand{
		Email: ptr(" Support@Example.com "), DisplayName: ptr(" Example Support "), QueueID: &desk.ID,
	})
	if err != nil {
		t.Fatal(err)
	}

	if support.Address != "support@example.com" || support.DisplayName != "Example Support" || !support.Valid ||
		support.QueueID == nil || *support.QueueID != desk.ID {
		t.Errorf("the address was kept as %+v", support)
	}

	missing := uint(999)

	for _, tc := range []struct {
		name  string
		cmd   command.SystemAddressCommand
		field string
	}{
		{"no address", command.SystemAddressCommand{DisplayName: ptr("Nobody")}, "email"},
		{"not an address", command.SystemAddressCommand{Email: ptr("not an address")}, "email"},
		{"too long an address", command.SystemAddressCommand{
			Email: ptr(strings.Repeat("a", model.MaxEmailLength) + "@example.com"),
		}, "email"},
		{"a name over two lines", command.SystemAddressCommand{
			Email: ptr("two@example.com"), DisplayName: ptr("Support\r\nBcc: everybody@example.com"),
		}, "displayName"},
		{"too long a comment", command.SystemAddressCommand{
			Email: ptr("long@example.com"), Comment: ptr(strings.Repeat("a", model.MaxSystemAddressCommentLength+1)),
		}, "comment"},
		{"a queue not there", command.SystemAddressCommand{Email: ptr("lost@example.com"), QueueID: &missing}, "queueId"},
		{"a retired queue", command.SystemAddressCommand{Email: ptr("old@example.com"), QueueID: &retired.ID}, "queueId"},
		{"a queue and none", command.SystemAddressCommand{
			Email: ptr("both@example.com"), QueueID: &desk.ID, ClearQueue: true,
		}, "queueId"},
	} {
		_, err := addresses.Create(ctx, tc.cmd)
		invalidFields(t, err, tc.field)
	}

	_, err = addresses.Create(ctx, command.SystemAddressCommand{Email: ptr("SUPPORT@example.com")})
	refusedWith(t, err, "systemAddressTaken")

	cleared, err := addresses.Update(ctx, support.ID, command.SystemAddressCommand{ClearQueue: true})
	if err != nil || cleared.QueueID != nil {
		t.Errorf("taking the queue away answered %+v, %v; want none", cleared, err)
	}

	desk.SystemAddressID = &support.ID
	if _, err := queues.Update(ctx, desk); err != nil {
		t.Fatal(err)
	}

	refusedWith(t, addresses.Delete(ctx, support.ID), "systemAddressInUse")

	desk.SystemAddressID = nil
	if _, err := queues.Update(ctx, desk); err != nil {
		t.Fatal(err)
	}

	if err := addresses.Delete(ctx, support.ID); err != nil {
		t.Errorf("deleting an address no queue sends from answered %v", err)
	}
}
