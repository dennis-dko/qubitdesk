//go:build integration

package integration

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/test/harness"
)

// internal/infrastructure/directory is the one package here that talks to
// something this project does not control, and until now nothing ran it. The
// synchronisation tests drive a fake directory, which proves the rules and
// nothing about the LDAP: not the bind, not the filter substitution, not the
// attribute names, and above all not whether the stable identifier comes back in
// a form this application can store.
//
// That last one is the reason this file exists. The identifier is what tells a
// renamed account from a departed one, and getting it wrong deletes people
// together with every hour they recorded. It cannot be checked against a fake,
// because a fake returns whatever the test told it to.
//
//	docker compose --profile ldap up -d --wait          (from test/)
//	QUBITDESK_TEST_LDAP=127.0.0.1:5389 go test -tags integration ./test/integration
//
// Or `task test:ldap`, which does both. The seed these cases rely on is
// test/ldap/people.ldif, and each entry in it is there for a case below. The
// directory around it - the suffix, ou=people and the bind account - is seeded
// by the image, which is the deployment one from deploy/ldap.

const ldapEnv = "QUBITDESK_TEST_LDAP"

// The seed's own values. Repeated here rather than shared with the compose file,
// because a test that reads its expectations from the thing under test proves
// only that it can read.
const (
	ldapBaseDN   = "dc=example,dc=com"
	ldapPeopleDN = "ou=people,dc=example,dc=com"
	ldapBindDN   = "cn=admin,dc=example,dc=com"
	ldapBindPass = "qubitdesk-test-password"
)

// requireLDAP skips unless a directory is configured and answering.
func requireLDAP(t *testing.T) (host string, port int) {
	t.Helper()

	address := os.Getenv(ldapEnv)
	if address == "" {
		t.Skipf("%s is not set; start test/docker-compose.yml's ldap profile to run this", ldapEnv)
	}

	host, rawPort, err := net.SplitHostPort(address)
	if err != nil {
		t.Fatalf("%s must be host:port, got %q: %v", ldapEnv, address, err)
	}

	port, err = strconv.Atoi(rawPort)
	if err != nil {
		t.Fatalf("%s has a port that is not a number: %q", ldapEnv, rawPort)
	}

	conn, err := net.DialTimeout("tcp", address, 5*time.Second)
	if err != nil {
		t.Skipf("%s is %q but nothing answers there: %v", ldapEnv, address, err)
	}

	_ = conn.Close()

	return host, port
}

// ldapSettings is the payload the Settings screen sends, with the seed's values.
func ldapSettings(host string, port int, baseDN string) map[string]any {
	return map[string]any{
		"enabled":        true,
		"host":           host,
		"port":           port,
		"startTls":       false,
		"useTls":         false,
		"bindDn":         ldapBindDN,
		"bindPassword":   ldapBindPass,
		"baseDn":         baseDN,
		"userFilter":     "(|(uid=%s)(mail=%s))",
		"nameAttribute":  "cn",
		"emailAttribute": "mail",
		"idAttribute":    "entryUUID",
		"defaultRole":    "",
	}
}

// configureLDAP points the running instance at the directory. It takes effect at
// once - the handler reconfigures the client on save - so no restart is needed.
func configureLDAP(t *testing.T, admin *client, host string, port int, baseDN string) {
	t.Helper()

	admin.must(admin.api(http.MethodPut, "/settings/ldap", ldapSettings(host, port, baseDN)),
		http.StatusOK)
}

// The probe behind the "Test connection" button, against a real server. It binds
// and searches, so a pass means the settings are usable rather than merely
// well-formed.
func TestTheDirectoryConnectionTestReachesARealServer(t *testing.T) {
	t.Parallel()

	host, port := requireLDAP(t)

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	var outcome struct {
		OK      bool   `json:"ok"`
		Message string `json:"message"`
	}

	admin.must(admin.api(http.MethodPost, "/settings/ldap/test",
		ldapSettings(host, port, ldapBaseDN)), http.StatusCreated, http.StatusOK).Data(t, &outcome)

	if !outcome.OK {
		t.Errorf("the connection test failed against the seeded directory: %s", outcome.Message)
	}

	// And a bind that cannot work has to fail, or the button says yes to
	// anything and is worse than no button.
	wrong := ldapSettings(host, port, ldapBaseDN)
	wrong["bindPassword"] = "not-the-password"

	admin.must(admin.api(http.MethodPost, "/settings/ldap/test", wrong),
		http.StatusCreated, http.StatusOK).Data(t, &outcome)

	if outcome.OK {
		t.Error("the connection test passed with a wrong bind password")
	}
}

// Signing in with a directory account, which is the whole point of the feature:
// the password is checked against the directory and the account appears locally
// on first success, carrying the name and address the directory holds.
func TestADirectoryAccountCanSignInAndIsCreatedLocally(t *testing.T) {
	t.Parallel()

	host, port := requireLDAP(t)

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	configureLDAP(t, admin, host, port, ldapBaseDN)

	alice := a.newClient()
	alice.signIn("alice@example.com", "alice-password")

	var me struct {
		User struct {
			Name       string   `json:"name"`
			Email      string   `json:"email"`
			Role       string   `json:"role"`
			Roles      []string `json:"roles"`
			IsExternal bool     `json:"isExternal"`
		} `json:"user"`
	}

	alice.must(alice.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &me)

	// Straight out of the directory: cn and mail, not something derived from
	// what was typed into the sign-in form.
	if me.User.Name != "Alice Anderson" {
		t.Errorf("the name came back as %q, want it read from the directory's cn", me.User.Name)
	}

	if me.User.Email != "alice@example.com" {
		t.Errorf("the address came back as %q", me.User.Email)
	}

	// The settings name no role, so it starts as any account nobody chose roles
	// for: the agent's day, Ticket Agent leading.
	want := model.NewAccountRoles()
	if me.User.Role != want[0] {
		t.Errorf("the account's main role is %q, want %q", me.User.Role, want[0])
	}

	slices.Sort(want)
	slices.Sort(me.User.Roles)

	if !slices.Equal(me.User.Roles, want) {
		t.Errorf("the account got the roles %q, want %q", me.User.Roles, want)
	}

	// Marked as the directory's, which is what stops the interface offering to
	// set a password that would never be checked.
	if !me.User.IsExternal {
		t.Error("the account is not marked as coming from the directory")
	}
}

// A directory account starts with the role the directory settings name.
//
// The case above names none, which cannot tell the setting from the roles both
// sign-in paths were handed at start-up - and those are what they gave, whatever
// the settings said, for as long as the setting existed. A role of the installation's own is the value
// that tells them apart, and it is saved on the running instance rather than
// before it starts, so what is checked is that a saved setting reaches the next
// arrival rather than the next start.
func TestADirectoryAccountStartsWithTheConfiguredDefaultRole(t *testing.T) {
	t.Parallel()

	host, port := requireLDAP(t)

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	admin.must(admin.api(http.MethodPost, "/roles", map[string]any{
		"name":        "contractor",
		"description": "Works tickets for a while",
		"permissions": []string{"tickets:read", "tickets:write"},
	}), http.StatusCreated)

	settings := ldapSettings(host, port, ldapBaseDN)
	settings["defaultRole"] = "contractor"

	admin.must(admin.api(http.MethodPut, "/settings/ldap", settings), http.StatusOK)

	alice := a.newClient()
	alice.signIn("alice@example.com", "alice-password")

	var me struct {
		User struct {
			Role string `json:"role"`
		} `json:"user"`
	}

	alice.must(alice.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &me)

	if me.User.Role != "contractor" {
		t.Errorf("the account got the role %q, want the configured default %q",
			me.User.Role, "contractor")
	}
}

// The filter substitutes the login name into every %s, so the same person can
// sign in by uid or by mail address.
func TestADirectoryAccountCanSignInByUidOrByMail(t *testing.T) {
	t.Parallel()

	host, port := requireLDAP(t)

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	configureLDAP(t, admin, host, port, ldapBaseDN)

	byUID := a.newClient()
	byUID.signIn("bob", "bob-password")
	byUID.must(byUID.api(http.MethodGet, "/me", nil), http.StatusOK)

	byMail := a.newClient()
	byMail.signIn("bob@example.com", "bob-password")
	byMail.must(byMail.api(http.MethodGet, "/me", nil), http.StatusOK)
}

// A wrong password has to be refused by the directory rather than quietly
// falling back to a local check that would let a stale local password in.
func TestAWrongDirectoryPasswordIsRefused(t *testing.T) {
	t.Parallel()

	host, port := requireLDAP(t)

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	configureLDAP(t, admin, host, port, ldapBaseDN)

	refused := a.newClient()

	response := refused.api(http.MethodPost, "/auth/login", map[string]string{
		"email": "alice@example.com", "password": "not-alice-password",
	})

	if response.Status == http.StatusOK || response.Status == http.StatusCreated {
		t.Fatalf("a wrong directory password was accepted: %s", response.Body)
	}
}

// A directory sign-in is not handed the account of whoever held the address
// before, and the log says why where the answer does not.
//
// Measured with a probe before this was refused: Alice's sign-in landed on the
// account under her address that recorded another entry, and wrote her identifier
// over its own - the predecessor's account and everything it had done were hers
// from then on. The
// answer stays as vague as any refused sign-in, so the line in the log is all an
// administrator has to go on when somebody says their password is not taken.
func TestADirectorySignInIsRefusedTheAccountOfAnotherEntry(t *testing.T) {
	t.Parallel()

	host, port := requireLDAP(t)

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	configureLDAP(t, admin, host, port, ldapBaseDN)

	created := admin.api(http.MethodPost, "/users", map[string]any{
		"name": "Who Had The Address", "email": "alice@example.com",
		"password": "a-predecessors-password",
	})

	var made struct {
		ID uint `json:"id"`
	}

	admin.must(created, http.StatusCreated).Data(t, &made)
	markAsDirectoryAccount(t, a, made.ID)

	predecessor := recordedIdentifier(t, a, made.ID)

	refused := a.newClient().api(http.MethodPost, "/auth/login", map[string]string{
		"email": "alice@example.com", "password": "alice-password",
	})

	if refused.Status != http.StatusUnauthorized {
		t.Fatalf("Alice's sign-in onto the account of another entry answered %d, want %d\n%s",
			refused.Status, http.StatusUnauthorized, refused.Body)
	}

	if got := recordedIdentifier(t, a, made.ID); got != predecessor {
		t.Errorf("the refused sign-in still wrote its identifier over the account's: %q, was %q",
			got, predecessor)
	}

	if !a.logShows(10*time.Second, predecessor, "alice@example.com") {
		t.Errorf("nothing in the log names the account and the entry it records:\n%s", a.Log())
	}
}

// The base DN decides who the directory even contains, and getting it wrong is
// invisible until somebody cannot sign in. Dave sits outside ou=people on
// purpose, so narrowing the base DN has to make him disappear.
func TestTheBaseDNDecidesWhoTheDirectoryContains(t *testing.T) {
	t.Parallel()

	host, port := requireLDAP(t)

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	// The whole tree: the contractor is found.
	configureLDAP(t, admin, host, port, ldapBaseDN)

	dave := a.newClient()
	dave.signIn("dave@example.com", "dave-password")
	dave.must(dave.api(http.MethodGet, "/me", nil), http.StatusOK)

	// Narrowed to ou=people: the same account is now outside it. A fresh
	// instance, because the first one has already created him locally and a
	// local account would answer without the directory being asked.
	b := start(t)
	narrowed := b.signInAsAdmin("a-much-better-password")
	configureLDAP(t, narrowed, host, port, ldapPeopleDN)

	response := b.newClient().api(http.MethodPost, "/auth/login", map[string]string{
		"email": "dave@example.com", "password": "dave-password",
	})

	if response.Status == http.StatusOK || response.Status == http.StatusCreated {
		t.Errorf("an account outside the base DN could sign in: %s", response.Body)
	}
}

// An entry with no mail address cannot be keyed on anything, so it is refused
// rather than given the login name as a substitute.
//
// Carol is in the seed for exactly this. Substituting the login name used to
// produce an account that signed in perfectly well and that the synchronisation
// then read as a departure - see the deletion test below, which is the harm this
// one prevents. The refusal says what is wrong, because whoever hits it has
// already proved their password and can do nothing about it themselves.
func TestAnEntryWithoutAMailAddressIsRefusedRatherThanGuessedAt(t *testing.T) {
	t.Parallel()

	host, port := requireLDAP(t)

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	configureLDAP(t, admin, host, port, ldapBaseDN)

	response := a.newClient().api(http.MethodPost, "/auth/login", map[string]string{
		"email": "carol", "password": "carol-password",
	})

	if response.Status == http.StatusOK || response.Status == http.StatusCreated {
		t.Errorf("an entry with no mail address was signed in: %s", response.Body)
	}

	// The answer itself stays vague on purpose - a caller who is not signed in
	// is told nothing about why. The reason belongs in the log, where the
	// administrator who has to fix the attribute will look, and without it a
	// misconfigured directory is indistinguishable from a mistyped password.
	if !eventually(func() bool { return strings.Contains(a.log(), "mail") }) {
		t.Errorf("nothing in the log says why the sign-in could not be completed:\n%s",
			truncate(a.log(), 1500))
	}

	// And no account was left behind by the attempt.
	var list struct {
		Items []struct {
			Name string `json:"name"`
		} `json:"items"`
	}

	admin.must(admin.api(http.MethodGet, "/users", nil), http.StatusOK).Data(t, &list)

	for _, user := range list.Items {
		if user.Name == "Carol Carpenter" {
			t.Error("an account was created for an entry with no mail address")
		}
	}
}

// The preview is what an administrator looks at before running a synchronisation
// that deletes people. It has to describe the real directory, and it must never
// delete anything itself.
func TestTheSynchronisationPreviewDescribesTheRealDirectory(t *testing.T) {
	t.Parallel()

	host, port := requireLDAP(t)

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	configureLDAP(t, admin, host, port, ldapBaseDN)

	preview := syncPreview(t, admin)

	if preview.Aborted != "" {
		t.Fatalf("the preview refused to run: %s", preview.Aborted)
	}

	// The seeded accounts that have a mail address are the ones it can create.
	// Carol has none and must not appear.
	for _, want := range []string{"alice@example.com", "bob@example.com", "dave@example.com"} {
		if !contains(preview.Created, want) {
			t.Errorf("the preview does not list %s, which the directory holds", want)
		}
	}

	if contains(preview.Created, "carol") {
		t.Error("the preview lists an entry that has no mail address")
	}

	// The built-in administrator is local and must never be proposed for
	// deletion: it is the way back into an installation.
	for _, user := range preview.Candidates {
		if user.Email == adminEmail {
			t.Error("the preview proposes deleting the built-in administrator")
		}
	}
}

// SyncPreview mirrors the preview response.
type SyncPreview struct {
	DirectoryUsers int    `json:"directoryUsers"`
	LocalExternal  int    `json:"localExternal"`
	DryRun         bool   `json:"dryRun"`
	Aborted        string `json:"aborted"`
	AbortCode      string `json:"abortCode"`
	AbortValues    []any  `json:"abortValues"`

	// Candidates are the accounts a real run would delete, with the number of
	// unfinished tickets each owns, which would lose their owner.
	Candidates []struct {
		Email   string `json:"email"`
		Tickets int    `json:"tickets"`
	} `json:"candidates"`

	// Deleted are the accounts a run removed; empty for a preview.
	Deleted []struct {
		Email string `json:"email"`
	} `json:"deleted"`

	Created []string `json:"created"`
}

func syncPreview(t *testing.T, admin *client) SyncPreview {
	t.Helper()

	var preview SyncPreview

	admin.must(admin.api(http.MethodPost, "/settings/ldap/sync/preview", nil),
		http.StatusCreated, http.StatusOK).Data(t, &preview)

	return preview
}

// A run a guard refuses says why in a way the screen can translate.
//
// The reason was an English sentence the screen printed as it came, so a German
// administrator read "Abgebrochen: would remove 1 of 3 directory accounts (33%),
// above the 25% safety limit ..." - the one message on the synchronisation
// screen that matters most, and the one left in the other language. It travels
// as a code with its figures now, the way every refusal does, and the sentence
// stays beside it for the log.
func TestARefusedSynchronisationSaysWhyWithACode(t *testing.T) {
	t.Parallel()

	host, port := requireLDAP(t)

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	configureLDAP(t, admin, host, port, ldapBaseDN)

	// Everybody the whole tree holds becomes a local account.
	admin.must(admin.api(http.MethodPost, "/settings/ldap/sync", nil),
		http.StatusCreated, http.StatusOK)

	// Narrowed, the contractor is outside it - one of three - and a quarter is
	// all a run may remove.
	configureLDAP(t, admin, host, port, ldapPeopleDN)
	admin.must(admin.api(http.MethodPut, "/settings/operational",
		map[string]any{"ldapSyncMaxDeleteRatio": 0.25}), http.StatusOK)

	preview := syncPreview(t, admin)

	if preview.Aborted == "" {
		t.Fatalf("the guard did not refuse the run, so this case measures nothing: %+v", preview)
	}

	if preview.AbortCode != "syncWouldRemoveTooMany" {
		t.Errorf("the refusal carries the code %q, want syncWouldRemoveTooMany; "+
			"the screen can only print %q as it came", preview.AbortCode, preview.Aborted)
	}

	if want := []any{1.0, 3.0, 33.0, 25.0}; fmt.Sprint(preview.AbortValues) != fmt.Sprint(want) {
		t.Errorf("the refusal's figures are %v, want %v", preview.AbortValues, want)
	}
}

// A run somebody confirmed deletes what they confirmed, or nothing.
//
// The screen previews, states the damage - "{n} account(s) and {h} time entries
// will be deleted irreversibly" - and on a yes starts a run, which asks the
// directory again. Whatever it answers then is what gets deleted: a directory
// that answered differently in between took accounts nobody was shown, and a
// preview that proposed nobody asked nothing at all while the run was free to
// remove up to the deletion limit. The confirmed ids travel with the run now,
// and a run whose answer no longer matches them changes nothing.
func TestAConfirmedSynchronisationDeletesOnlyWhatWasConfirmed(t *testing.T) {
	t.Parallel()

	host, port := requireLDAP(t)

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	configureLDAP(t, admin, host, port, ldapBaseDN)

	admin.must(admin.api(http.MethodPost, "/settings/ldap/sync", nil),
		http.StatusCreated, http.StatusOK)

	// Narrowed after the preview somebody said yes to - which proposed nobody.
	configureLDAP(t, admin, host, port, ldapPeopleDN)

	var refused SyncPreview

	admin.must(admin.api(http.MethodPost, "/settings/ldap/sync?confirmed=", nil),
		http.StatusCreated, http.StatusOK).Data(t, &refused)

	if refused.AbortCode != "syncDiffersFromPreview" {
		t.Errorf("a run confirmed for nobody answered %+v, want it refused as differing "+
			"from the preview", refused)
	}

	var accounts listOf[struct {
		ID    uint   `json:"id"`
		Email string `json:"email"`
	}]

	admin.must(admin.api(http.MethodGet, "/users", nil), http.StatusOK).Data(t, &accounts)

	var dave uint

	for _, account := range accounts.Items {
		if account.Email == "dave@example.com" {
			dave = account.ID
		}
	}

	if dave == 0 {
		t.Fatalf("the run deleted dave@example.com, whom nobody had confirmed; accounts: %+v",
			accounts.Items)
	}

	// Confirmed for exactly him, it runs.
	var ran SyncPreview

	admin.must(admin.api(http.MethodPost, path("/settings/ldap/sync?confirmed=", dave), nil),
		http.StatusCreated, http.StatusOK).Data(t, &ran)

	if ran.Aborted != "" {
		t.Errorf("a run confirmed for exactly the account it would delete was refused: %s", ran.Aborted)
	}
}

// The one that matters most, and the reason the two code paths above have to
// agree with each other.
//
// Signing in creates a local account from a directory entry. The
// synchronisation then compares the local accounts against the directory's own
// list and deletes the ones the directory no longer holds - together with every
// hour recorded against them. So an entry that can sign in but does not appear
// in that list is an account that is created and then deleted by the next run,
// and whoever recorded time against it has no way to know.
func TestAnAccountThatCanSignInIsNeverProposedForDeletion(t *testing.T) {
	t.Parallel()

	host, port := requireLDAP(t)

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	configureLDAP(t, admin, host, port, ldapBaseDN)

	// Everyone in the seed, including the entry with no mail address. Whether
	// each one gets in is not the assertion here - the assertion is that
	// whoever did get in is not then proposed for deletion, and an account that
	// cannot sign in at all trivially satisfies it.
	for _, who := range []struct{ login, password string }{
		{"alice@example.com", "alice-password"},
		{"bob@example.com", "bob-password"},
		{"dave@example.com", "dave-password"},
		{"carol", "carol-password"},
	} {
		a.newClient().api(http.MethodPost, "/auth/login", map[string]string{
			"email": who.login, "password": who.password,
		})
	}

	preview := syncPreview(t, admin)

	if preview.Aborted != "" {
		t.Fatalf("the preview refused to run: %s", preview.Aborted)
	}

	for _, candidate := range preview.Candidates {
		t.Errorf("%q signed in from the directory and the next synchronisation would delete it, "+
			"leaving %d unfinished ticket(s) without an owner", candidate.Email, candidate.Tickets)
	}
}

// The schedule is stored with the rest of the directory settings but is the one
// of them that cannot be applied at once: a cron job is registered while the
// application starts, and cannot be added to a scheduler that is already
// running. So it is administered, stored, and picked up by the next start - the
// same shape as the database connection and the log level.
//
// It is checked without a directory, because none of this needs one: the schedule
// decides whether a job is registered, not whether it can reach anything.
func TestTheDirectoryScheduleIsAdministeredAndAppliedAtTheNextStart(t *testing.T) {
	t.Parallel()

	if dsn := os.Getenv(harness.DSNEnv); dsn != "" {
		t.Skip("this test shares a SQLite file between two instances")
	}

	shared := harness.SharedDatabase(t)

	// No schedule in the environment, so anything that runs came from the
	// setting rather than from the file.
	first := start(t, "DB_NAME="+shared, "LDAP_SYNC_SCHEDULE=")
	admin := first.signInAsAdmin("a-much-better-password")

	// An expression the scheduler cannot read is refused. Its own answer to one
	// is a line in the log and no job, so an administrator would be told their
	// nightly reconciliation was saved and it would simply never run.
	for _, bad := range []string{"* * *", "0 4 * *", "99 4 * * *", "0 4 * * 9", "every night", "*/0 * * * *"} {
		settings := ldapSettings("ldap.example.com", 389, ldapBaseDN)
		settings["enabled"] = false
		settings["syncSchedule"] = bad

		if got := admin.api(http.MethodPut, "/settings/ldap", settings).Status; got == http.StatusOK {
			t.Errorf("the schedule %q was accepted", bad)
		}
	}

	settings := ldapSettings("ldap.example.com", 389, ldapBaseDN)
	settings["enabled"] = false
	settings["syncSchedule"] = "0 4 * * *"

	admin.must(admin.api(http.MethodPut, "/settings/ldap", settings), http.StatusOK)

	// Waiting, because this process built its scheduler before the setting
	// existed.
	running, stored, found := restartState(t, admin).pendingFor("directorySchedule")
	if !found {
		t.Fatal("a saved directory schedule is not reported as waiting for a restart")
	}

	if running != "" || stored != "0 4 * * *" {
		t.Errorf("reported %q -> %q, want \"\" -> \"0 4 * * *\"", running, stored)
	}

	// The next start registers it, and says so - which is also the only way to
	// see from outside that a cron job exists at all.
	second := start(t, "DB_NAME="+shared, "LDAP_SYNC_SCHEDULE=", "LOG_LEVEL=INFO")

	// Two substrings rather than the whole sentence: the log is JSON, so the
	// quotes around the expression arrive escaped and matching the line verbatim
	// would fail for a reason that has nothing to do with scheduling.
	if !eventually(func() bool {
		log := second.Log()

		return strings.Contains(log, "directory reconciliation scheduled at") &&
			strings.Contains(log, "0 4 * * *")
	}) {
		t.Errorf("the second instance did not schedule the stored expression:\n%s",
			truncate(second.Log(), 2000))
	}

	fresh := second.newClient()
	fresh.signIn(adminEmail, "a-much-better-password")

	if _, _, still := restartState(t, fresh).pendingFor("directorySchedule"); still {
		t.Error("the schedule is still reported as waiting after the restart that applied it")
	}
}
