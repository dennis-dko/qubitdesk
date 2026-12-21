//go:build integration

package integration

import (
	"net/http"
	"strconv"
	"testing"
)

type queueResponse struct {
	ID       uint   `json:"id"`
	Name     string `json:"name"`
	ParentID *uint  `json:"parentId"`
	Reach    string `json:"reach"`
	Access   []struct {
		RoleID uint   `json:"roleId"`
		Level  string `json:"level"`
	} `json:"access"`
}

type queueList struct {
	Items []queueResponse `json:"items"`
}

func queuePath(id uint) string { return "/queues/" + strconv.FormatUint(uint64(id), 10) }

// An agent sees the queues their role reaches and nothing of the others: a queue
// they do not reach is not in the list and not found by its id - never refused,
// because the difference between the two is what they may not learn. They are
// shown their own line of a queue's access, and not who else reaches it. The
// agent of this suite works in the Service Desk and its Monitoring through the
// Service Desk's ticket role, and not in the Junk.
func TestAnAgentSeesOnlyTheQueuesTheirRoleReaches(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	agent := a.signInAsAgent(admin, "Agent", "agent@example.com")

	var second queueResponse

	admin.must(admin.api(http.MethodPost, "/queues", map[string]any{"name": "Second level"}),
		http.StatusCreated).Data(t, &second)

	var seen queueList

	agent.must(agent.api(http.MethodGet, "/queues", nil), http.StatusOK).Data(t, &seen)

	shipped := map[string]bool{"Service Desk": true, "Monitoring": true}

	var desk *queueResponse

	for i, queue := range seen.Items {
		if !shipped[queue.Name] || queue.Reach != "write" {
			t.Errorf("an agent sees %q, reached as %q; want only the Service Desk's teams, to work in", queue.Name, queue.Reach)
		}

		if queue.Name == "Service Desk" {
			desk = &seen.Items[i]
		}
	}

	if len(seen.Items) != len(shipped) || desk == nil {
		t.Fatalf("an agent sees %+v; want the Service Desk and its Monitoring", seen.Items)
	}

	if len(desk.Access) != 1 {
		t.Errorf("an agent is shown %d lines of the desk's access, want only their own", len(desk.Access))
	}

	if hidden := agent.api(http.MethodGet, queuePath(second.ID), nil); hidden.Status != http.StatusNotFound {
		t.Errorf("a queue the agent does not reach was answered %d, want 404", hidden.Status)
	}

	agentRole := desk.Access[0].RoleID

	admin.must(admin.api(http.MethodPut, queuePath(second.ID), map[string]any{
		"access": []map[string]any{{"roleId": agentRole, "level": "read"}},
	}), http.StatusOK)

	var reached queueResponse

	agent.must(agent.api(http.MethodGet, queuePath(second.ID), nil), http.StatusOK).Data(t, &reached)

	if reached.Reach != "read" {
		t.Errorf("once the agents may read the queue, an agent reaches it as %q", reached.Reach)
	}

	if refused := agent.api(http.MethodPost, "/queues", map[string]any{"name": "Mine"}); refused.Status != http.StatusForbidden {
		t.Errorf("an agent creating a queue was answered %d, want 403", refused.Status)
	}
}

// Queues form a tree that cannot loop, a queue other queues sit under is not
// deleted from under them, and every change is in the administration log.
func TestTheQueuesAreAdministeredAndLogged(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	desk := theDesk(t, admin)

	var child queueResponse

	admin.must(admin.api(http.MethodPost, "/queues", map[string]any{
		"name": "Second Level", "parentId": desk, "followUp": "new-ticket", "unlockMinutes": 60,
	}), http.StatusCreated).Data(t, &child)

	if child.ParentID == nil || *child.ParentID != desk {
		t.Errorf("the new queue sits under %v, want the desk", child.ParentID)
	}

	looped := admin.api(http.MethodPut, queuePath(desk), map[string]any{"parentId": child.ID})
	if looped.Status != http.StatusBadRequest || errorCode(t, looped) != "queueUnderItself" {
		t.Errorf("putting the desk under its own child was answered %d %s, want 400 queueUnderItself",
			looped.Status, looped.Body)
	}

	parent := admin.api(http.MethodDelete, queuePath(desk), nil)
	if parent.Status != http.StatusConflict || errorCode(t, parent) != "queueHasChildren" {
		t.Errorf("deleting the desk with a queue under it was answered %d %s, want 409 queueHasChildren",
			parent.Status, parent.Body)
	}

	var moved queueResponse

	admin.must(admin.api(http.MethodPut, queuePath(child.ID), map[string]any{"clearParent": true}),
		http.StatusOK).Data(t, &moved)

	if moved.ParentID != nil {
		t.Errorf("clearing the parent left the queue under %d", *moved.ParentID)
	}

	var log adminChanges

	admin.must(admin.api(http.MethodGet, "/admin/changes", nil), http.StatusOK).Data(t, &log)

	recorded := map[string]bool{}
	for _, entry := range log.Entries {
		recorded[entry.Action] = true
	}

	if !recorded["queue.created"] || !recorded["queue.updated"] {
		t.Errorf("the administration log holds %v, want the queue made and changed", recorded)
	}

	admin.must(admin.api(http.MethodDelete, queuePath(child.ID), nil), http.StatusNoContent)
}

// systemAddress sets up a system address taking mail into the queue and has
// the queue send from it.
func systemAddress(t *testing.T, admin *client, queue uint, address string) uint {
	t.Helper()

	var made struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/system-addresses", map[string]any{
		"email": address, "displayName": "Example Support", "queueId": queue,
	}), http.StatusCreated).Data(t, &made)
	admin.must(admin.api(http.MethodPut, queuePath(queue), map[string]any{"systemAddressId": made.ID}), http.StatusOK)

	return made.ID
}

// A system address is kept in small letters and is no other address's, on
// every database; several queues send from one, a queue an address takes mail
// into is not deleted from under it, and an address a queue sends from is not
// deleted either. A queue's name is no other queue's.
func TestASystemAddressIsNoOtherAndStaysWhileItIsUsed(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)

	var made struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/queues", map[string]any{"name": "Email support"}), http.StatusCreated).
		Data(t, &made)

	support := systemAddress(t, admin, made.ID, "Support@Example.com")
	admin.must(admin.api(http.MethodPut, queuePath(desk), map[string]any{"systemAddressId": support}), http.StatusOK)

	var read struct {
		Email           string `json:"email"`
		SystemAddressID *uint  `json:"systemAddressId"`
	}

	admin.must(admin.api(http.MethodGet, "/system-addresses/"+strconv.FormatUint(uint64(support), 10), nil),
		http.StatusOK).Data(t, &read)

	if read.Email != "support@example.com" {
		t.Errorf("the address reads back as %q; want it in small letters", read.Email)
	}

	admin.must(admin.api(http.MethodGet, queuePath(desk), nil), http.StatusOK).Data(t, &read)

	if read.SystemAddressID == nil || *read.SystemAddressID != support {
		t.Errorf("the desk sends from %v; want the support address it shares", read.SystemAddressID)
	}

	for name, tc := range map[string]struct {
		method, path string
		body         map[string]any
		code         string
	}{
		"the same address": {
			http.MethodPost, "/system-addresses", map[string]any{"email": "support@example.com"}, "systemAddressTaken",
		},
		"a queue's name again": {
			http.MethodPost, "/queues", map[string]any{"name": "Email support"}, "queueNameTaken",
		},
		"deleting an address queues send from": {
			http.MethodDelete, "/system-addresses/" + strconv.FormatUint(uint64(support), 10), nil, "systemAddressInUse",
		},
		"deleting a queue an address takes mail into": {
			http.MethodDelete, queuePath(made.ID), nil, "queueHasSystemAddresses",
		},
	} {
		got := admin.api(tc.method, tc.path, tc.body)
		if got.Status != http.StatusConflict || errorCode(t, got) != tc.code {
			t.Errorf("%s was answered %d %s, want 409 %s", name, got.Status, got.Body, tc.code)
		}
	}
}
