package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	domainservice "github.com/dennis-dko/qubitdesk/internal/domain/service"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// DirectoryLister reads the accounts a directory holds. It is an interface so
// this service does not depend on the LDAP client and can be tested without a
// directory.
type DirectoryLister interface {
	Enabled() bool
	ListUsers(ctx context.Context) ([]ExternalUser, error)
}

// LDAPSyncService reconciles the local accounts with the directory.
//
// The directory is only ever read. Everything this service changes happens in
// the application's own database.
type LDAPSyncService struct {
	directory DirectoryLister
	users     repository.UserRepository
	roles     repository.RoleRepository
	owned     OwnedTickets
	purger    UserPurger

	// sessions ends the sessions of an account the directory switched off; see
	// applyDirectoryAccess.
	sessions repository.SessionRepository

	// runs keeps what each run changed, and nothing about whom; see
	// model.DirectoryRun. Nil keeps nothing, which only a test wants.
	runs repository.DirectoryRunRepository

	// maxDeleteRatio caps how much of the external population one run may
	// remove. A directory that answers with a truncated list would otherwise
	// read as a mass departure.
	maxDeleteRatio float64

	// limits, when attached, supplies the administered ratio instead, so the
	// safety net can be adjusted without a restart.
	limits *LimitsProvider

	defaultRoles []string

	// running is held for the whole of a run that changes anything, and taken
	// rather than waited on.
	//
	// The schedule and the button share this service, and two administrators can
	// press the button at once. Two runs read the same directory and the same
	// accounts, so they choose the same departures, and the second to reach one
	// found it already purged, was refused with "user not found" and stopped
	// part-way, having deleted whatever it reached first. Nothing was lost - each
	// purge is its own transaction - but the run that stopped reported a failure
	// about an account it never touched. A preview changes nothing and does not
	// take it.
	running sync.Mutex

	metrics
}

// WithMetrics attaches the recorder. Optional: without it the synchronisation
// works and records nothing.
func (s *LDAPSyncService) WithMetrics(recorder Recorder) *LDAPSyncService {
	s.recorder = recorder

	return s
}

// UserPurger removes a user together with everything referencing them.
type UserPurger interface {
	PurgeUser(ctx context.Context, userID uint) error
}

// NewLDAPSyncService takes two settings beside its repositories. maxDeleteRatio
// is the share of the directory's accounts one run may remove, which WithLimits
// lets the Settings screen move without a restart; defaultRoles are the roles an
// account the directory brings in starts with when the directory settings name
// none that may be given - see rolesForArrival - and the roles a new account is
// given when empty.
func NewLDAPSyncService(
	directory DirectoryLister,
	users repository.UserRepository,
	roles repository.RoleRepository,
	owned OwnedTickets,
	purger UserPurger,
	sessions repository.SessionRepository,
	runs repository.DirectoryRunRepository,
	maxDeleteRatio float64,
	defaultRoles []string,
) *LDAPSyncService {
	if len(defaultRoles) == 0 {
		defaultRoles = model.NewAccountRoles()
	}

	return &LDAPSyncService{
		directory:      directory,
		users:          users,
		roles:          roles,
		owned:          owned,
		purger:         purger,
		sessions:       sessions,
		runs:           runs,
		maxDeleteRatio: maxDeleteRatio,
		defaultRoles:   defaultRoles,
	}
}

// Preview reports what a synchronisation would change, without changing it.
func (s *LDAPSyncService) Preview(ctx context.Context) (*SyncReport, error) {
	return s.run(ctx, true, nil)
}

// Sync reconciles the local accounts with the directory.
//
// Accounts the directory no longer holds are removed together with their
// tokens and sessions, and the tickets they owned are left without an owner.
// Accounts the directory has and this installation does not are created.
func (s *LDAPSyncService) Sync(ctx context.Context) (*SyncReport, error) {
	report, err := s.run(ctx, false, nil)

	return report, s.record(ctx, false, report, err)
}

// SyncAsConfirmed is Sync bound to what somebody agreed to: it deletes exactly
// the accounts named, or nothing at all.
//
// A confirmation is given against a preview, and the run asks the directory
// again, so whatever the directory answers in between is what would be deleted.
// Unbound, an answer that had moved took accounts nobody was shown, and a
// preview proposing nobody asked nothing while the run was free to remove up to
// the deletion limit. A run whose candidates are not the confirmed ones is
// refused with them in the report, so the screen can show them and ask again,
// and it creates nothing either: the answer is not the one that was looked at.
//
// Sync stays unbound for the scheduled run, which has nobody to ask and is held
// by the deletion limit alone.
func (s *LDAPSyncService) SyncAsConfirmed(ctx context.Context, confirmed []uint) (*SyncReport, error) {
	agreed := make(map[uint]bool, len(confirmed))
	for _, id := range confirmed {
		agreed[id] = true
	}

	report, err := s.run(ctx, false, func(report *SyncReport) *apperror.Error {
		same := len(report.Candidates) == len(agreed)

		for _, candidate := range report.Candidates {
			same = same && agreed[candidate.UserID]
		}

		if same {
			return nil
		}

		return apperror.Conflictf("the directory now answers differently from the preview "+
			"that was confirmed: this run would delete %d account(s), so nothing was changed; "+
			"preview again", len(report.Candidates)).
			WithCode("syncDiffersFromPreview", len(report.Candidates))
	})

	return report, s.record(ctx, true, report, err)
}

// record keeps what a run changed - when, whether somebody confirmed it, how
// many accounts it removed or added and how many tickets that left without an
// owner - and nothing about whom; see
// model.DirectoryRun. A run that changed nothing leaves nothing, and neither does
// a preview, which never comes here.
//
// Written on the way out of a run that stopped part-way too, and past a
// cancelled request: what was deleted stays deleted whether or not the caller is
// still waiting, so the record of it must not depend on that. A record that
// cannot be written is the run's failure as well, beside whatever the run itself
// returned, because without it the deletion is once again recorded nowhere that
// lasts.
func (s *LDAPSyncService) record(ctx context.Context, confirmed bool, report *SyncReport, err error) error {
	if s.runs == nil || report == nil || (len(report.Deleted) == 0 && len(report.Created) == 0) {
		return err
	}

	run := &model.DirectoryRun{
		RanAt:     time.Now().UTC(),
		Confirmed: confirmed,
		Deleted:   len(report.Deleted),
		Created:   len(report.Created),
	}

	for _, deleted := range report.Deleted {
		run.TicketsReleased += deleted.Tickets
	}

	if recordErr := s.runs.Record(context.WithoutCancel(ctx), run); recordErr != nil {
		return errors.Join(err, apperror.Internal(fmt.Errorf(
			"the run removed %d and added %d account(s), and its record could not be kept: %w",
			run.Deleted, run.Created, recordErr)))
	}

	return err
}

// Runs returns the most recent records of what runs changed, newest first.
func (s *LDAPSyncService) Runs(ctx context.Context, limit int) ([]*model.DirectoryRun, error) {
	if s.runs == nil {
		return []*model.DirectoryRun{}, nil
	}

	return s.runs.Latest(ctx, limit)
}

// HoldOff keeps every run that changes anything from starting until release is
// called, for whatever is about to replace the process, and holds nothing while
// a run is under way.
//
// A run's purges stay done, each in its own transaction, while the lines naming
// the accounts and the record of the run are written only once it returns - so
// a process replaced under a run leaves people's hours deleted and named
// nowhere. A preview changes nothing and is not held off.
func (s *LDAPSyncService) HoldOff() (release func(), held bool) {
	if !s.running.TryLock() {
		return nil, false
	}

	return sync.OnceFunc(s.running.Unlock), true
}

// run is the body Sync, SyncAsConfirmed and Preview share; dryRun decides
// whether the deletions are carried out or only reported, and approve, when
// given, is a last guard that may refuse the run once its candidates are known.
//
//nolint:cyclop // the guards are the point of this function; splitting them across helpers would scatter the reasons a destructive run is refused
func (s *LDAPSyncService) run(
	ctx context.Context,
	dryRun bool,
	approve func(*SyncReport) *apperror.Error,
) (*SyncReport, error) {
	if !s.directory.Enabled() {
		return nil, apperror.Conflictf("no directory is configured").WithCode("noDirectory")
	}

	if !dryRun {
		if !s.running.TryLock() {
			return nil, apperror.Conflictf("a directory synchronisation is already running").
				WithCode("syncAlreadyRunning")
		}

		defer s.running.Unlock()
	}

	directoryUsers, err := s.directory.ListUsers(ctx)
	if err != nil {
		// A failed read must never be treated as "the directory is empty".
		return nil, apperror.Internal(err)
	}

	report := &SyncReport{DirectoryUsers: len(directoryUsers), DryRun: dryRun}

	// Two indexes: the stable identifier is authoritative, the mail address
	// only covers accounts that predate identifiers being recorded.
	byID := make(map[string]ExternalUser, len(directoryUsers))
	byEmail := make(map[string]ExternalUser, len(directoryUsers))

	// An entry without an address counts by its identifier alone; under the
	// address index it would only stand for every other entry without one.
	for _, u := range directoryUsers {
		if u.ID != "" {
			byID[u.ID] = u
		}

		if email := normalizeEmail(u.Email); email != "" {
			byEmail[email] = u
		}
	}

	localUsers, err := s.users.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	knownIDs := make(map[string]bool, len(localUsers))
	knownEmails := make(map[string]bool, len(localUsers))

	// Whole seconds, as MySQL keeps them, for the moment a run takes accounts
	// out of use.
	now := time.Now().Truncate(time.Second)

	for _, user := range localUsers {
		knownEmails[normalizeEmail(user.Email)] = true

		if user.ExternalID != "" {
			knownIDs[user.ExternalID] = true
		}

		// Only directory-backed accounts are in scope. A local account was
		// never in the directory, so its absence there means nothing.
		if !user.IsExternal {
			continue
		}

		// The built-in administrator is never removed: it is the guaranteed
		// way back into an installation.
		if user.IsSystem {
			continue
		}

		report.LocalExternal++

		if entry, held := s.entryOf(user, byID, byEmail); held {
			planDirectoryAccess(report, user, entry, now)

			continue
		}

		// Nor an account an administrator took out of use, gone from the
		// directory or not: deactivating somebody who leaves is how their name on
		// what they wrote outlives their entry, and a run that purged them anyway
		// would undo the one thing it was done for. One the directory took out of
		// use is not that - its entry gone, it has left, as an entry gone always
		// meant.
		if user.AccessAt(now) != model.AccessActive && !user.DeactivatedByDirectory {
			continue
		}

		count, countErr := s.owned.CountUnfinishedOwnedBy(ctx, user.ID)
		if countErr != nil {
			return nil, countErr
		}

		report.Candidates = append(report.Candidates, SyncCandidate{
			UserID: user.ID, Name: user.Name, Email: user.Email, Tickets: count,
		})
	}

	sort.Slice(report.Candidates, func(i, j int) bool {
		return report.Candidates[i].Email < report.Candidates[j].Email
	})

	// A run's report names what it changed, as Deleted names whom it removed,
	// and the plan is a preview's to show. So a run takes the plan out here,
	// before the guards, and applyDirectoryAccess names each account as it
	// changes it: a refused run, or one that stopped first, changed nobody.
	planned := accessPlan{off: report.SwitchedOff, on: report.SwitchedOn}

	if !dryRun {
		report.SwitchedOff, report.SwitchedOn = nil, nil
	}

	// An empty directory answer is almost always a broken filter, a wrong
	// base DN or an outage - not everybody leaving at once.
	//
	// Asked of the entries with an address, because an answer in which nobody
	// has one is the same thing: a mail attribute that names nothing. Those
	// entries used to be dropped before they got here, so the answer arrived
	// empty; listed by their identifiers now, they would otherwise let the run
	// go on and condemn every account kept by its address alone.
	if len(byEmail) == 0 {
		report.abort(apperror.Conflictf(
			"the directory returned nobody with a mail address; refusing to delete anyone").
			WithCode("syncDirectoryAnsweredEmpty"))

		return report, nil
	}

	if reason := s.exceedsRatio(ctx, report); reason != nil {
		report.abort(reason)

		return report, nil
	}

	if approve != nil {
		if reason := approve(report); reason != nil {
			report.abort(reason)

			return report, nil
		}
	}

	// The report goes back with the error here too: createMissing may have
	// written accounts before it failed, and what it wrote is in the report.
	if err := s.createMissing(ctx, directoryUsers, knownIDs, knownEmails, report, dryRun); err != nil {
		return report, stoppedPartWay(report, err)
	}

	if dryRun {
		return report, nil
	}

	if err := s.applyDirectoryAccess(ctx, report, planned, now); err != nil {
		return report, stoppedPartWay(report, err)
	}

	for _, candidate := range report.Candidates {
		if err := s.purger.PurgeUser(ctx, candidate.UserID); err != nil {
			// The report goes back with the error, and that is the point rather
			// than tidiness. Each purge is its own transaction, so the ones before
			// this are done and cannot be undone - and the only record of an
			// irreversible deletion is the line a caller writes from
			// report.Deleted. Returning nil here left a run that removed three
			// accounts and then lost the database saying "directory sync failed"
			// and nothing else: three people's accounts gone, and nothing naming
			// them.
			return report, stoppedPartWay(report, err)
		}

		report.Deleted = append(report.Deleted, candidate)

		// Counted one at a time, and only after the deletion actually happened.
		// This is the one operation here that removes people, so the number that
		// matters is what was done, not what was planned.
		s.count(ctx, MetricDirectoryAccounts, "action", "deleted")
	}

	return report, nil
}

// stoppedPartWay is the error a run ends with once it has changed something: the
// cause, counted with how many accounts it had already deleted and created.
//
// The report names them and the caller logs it, but a screen that started the
// run was answered with the error alone, and went on showing the preview - a
// number of accounts that "would be deleted", some of them already gone, under a
// sentence saying the run had failed. The counts travel with the error so the
// screen can say what did happen, and the cause stays the original for the log.
// A run that changed nothing ends with its cause as it was.
func stoppedPartWay(report *SyncReport, cause error) error {
	if len(report.Deleted) == 0 && len(report.Created) == 0 {
		return cause
	}

	return apperror.Internal(cause).
		WithCode("syncStoppedPartWay", len(report.Deleted), len(report.Created))
}

// entryOf is the directory's entry for this account, and whether the directory
// still holds it.
//
// The stable identifier decides whenever the account has one: a renamed
// mailbox then keeps matching, instead of looking like a departure that would
// take the person's account with it. Only an account with no identifier
// yet - one created before identifiers were recorded - falls back to the mail
// address.
//
// So does an entry that arrives with no identifier, which is every entry once
// the identifier attribute is cleared. An entry with an identifier of its own
// under the account's address is a different entry, a successor who inherited
// the mailbox; one with none says nothing of the kind, and reading its silence
// as a departure deleted people the directory still held.
func (s *LDAPSyncService) entryOf(
	user *model.User,
	byID map[string]ExternalUser,
	byEmail map[string]ExternalUser,
) (ExternalUser, bool) {
	if user.ExternalID != "" {
		if entry, found := byID[user.ExternalID]; found {
			return entry, true
		}
	}

	entry, found := byEmail[normalizeEmail(user.Email)]
	if found && (user.ExternalID == "" || entry.ID == "") {
		return entry, true
	}

	return ExternalUser{}, false
}

// planDirectoryAccess notes an account whose standing here the directory's
// changes: in use here and switched off there - Active Directory's disabled
// flag, or an expiry passed - or taken out of use here by a run and switched on
// there again. An account an administrator took out of use is theirs to put
// back, whatever the directory says, and one they put back is taken out again
// by the next run while the directory still has it switched off.
func planDirectoryAccess(report *SyncReport, user *model.User, entry ExternalUser, now time.Time) {
	account := SyncAccount{UserID: user.ID, Name: user.Name, Email: user.Email}
	inUse := user.AccessAt(now) == model.AccessActive

	switch {
	case entry.Disabled && inUse:
		report.SwitchedOff = append(report.SwitchedOff, account)
	case !entry.Disabled && !inUse && user.DeactivatedByDirectory:
		report.SwitchedOn = append(report.SwitchedOn, account)
	}
}

// accessPlan is what planDirectoryAccess noted for a run, kept apart from the
// report, which names only what the run changed.
type accessPlan struct{ off, on []SyncAccount }

// applyDirectoryAccess takes out of use the accounts the directory switched off,
// and puts back those it switched on again, as planDirectoryAccess noted them -
// marked as the directory's doing, so that a run puts back only what a run took
// out of use. Each is named in the report, and counted, once its change is made.
//
// The sessions of an account switched off end here, as they do on the
// administrator's route: they would be refused while it is out of use anyway,
// but one outliving its return - the directory's or an administrator's - would
// let somebody back in without signing in again. After the change rather than
// before it, so that no session can be opened in between.
func (s *LDAPSyncService) applyDirectoryAccess(
	ctx context.Context, report *SyncReport, planned accessPlan, now time.Time,
) error {
	for _, account := range planned.off {
		if err := s.users.SetAccess(ctx, &model.User{
			ID: account.UserID, DeactivatedAt: &now, DeactivatedByDirectory: true,
		}); err != nil {
			return fmt.Errorf("take account %d out of use: %w", account.UserID, err)
		}

		report.SwitchedOff = append(report.SwitchedOff, account)
		s.count(ctx, MetricDirectoryAccounts, "action", "switchedOff")

		if err := s.sessions.DeleteForUser(ctx, account.UserID); err != nil {
			return fmt.Errorf("end the sessions of account %d, switched off: %w", account.UserID, err)
		}
	}

	for _, account := range planned.on {
		if err := s.users.SetAccess(ctx, &model.User{ID: account.UserID}); err != nil {
			return fmt.Errorf("put account %d back in use: %w", account.UserID, err)
		}

		report.SwitchedOn = append(report.SwitchedOn, account)
		s.count(ctx, MetricDirectoryAccounts, "action", "switchedOn")
	}

	return nil
}

// exceedsRatio reports why the run is refused when it would remove more of the
// directory-backed population than the configured share, or nil when it would not.
func (s *LDAPSyncService) exceedsRatio(ctx context.Context, report *SyncReport) *apperror.Error {
	ratioLimit := s.deleteRatio(ctx)
	if ratioLimit <= 0 || report.LocalExternal == 0 || len(report.Candidates) == 0 {
		return nil
	}

	ratio := float64(len(report.Candidates)) / float64(report.LocalExternal)
	if ratio <= ratioLimit {
		return nil
	}

	removing, of := len(report.Candidates), report.LocalExternal
	share, limit := refusedShare(ratio, ratioLimit)

	return apperror.Conflictf(
		"would remove %d of %d directory accounts (%v%%), above the %v%% safety limit; "+
			"check the directory filter and base DN, then raise the deletion limit under "+
			"Operation and limits, or LDAP_SYNC_MAX_DELETE_RATIO, if this really is intended",
		removing, of, share, limit).
		WithCode("syncWouldRemoveTooMany", removing, of, share, limit)
}

// refusedShare writes the share a run would remove and the limit it passes, as
// percentages a refusal can put side by side.
//
// The limit as it was set, and the share as a whole number unless rounding would
// make it no larger than the limit: both were rounded, so 126 of 250 accounts -
// 50.4% - read "(50%), above the 50% safety limit", which is wrong on its face,
// and a limit of 12.5% was shown as 13%. The share then gets a decimal at a time
// until it shows the difference the guard measured.
func refusedShare(ratio, ratioLimit float64) (float64, float64) {
	limit := math.Round(ratioLimit*100*1000) / 1000

	for scale := 1.0; scale <= 10000; scale *= 10 {
		if share := math.Round(ratio*100*scale) / scale; share > limit {
			return share, limit
		}
	}

	return ratio * 100, limit
}

// createMissing adds accounts the directory holds and this installation does
// not, so people can be prepared before their first sign-in.
func (s *LDAPSyncService) createMissing(
	ctx context.Context,
	directoryUsers []ExternalUser,
	knownIDs map[string]bool,
	knownEmails map[string]bool,
	report *SyncReport,
	dryRun bool,
) error {
	// Resolved once per role the answer names rather than once per entry: every
	// entry of one answer carries the same default role, read from the settings
	// the client held when it listed them. So the roles are held for the whole
	// loop rather than per account: a role found for the first arrival is handed
	// to the last, and must not be deleted in between.
	arrivals := map[string][]*model.Role{}

	release := s.roles.Hold()
	defer release()

	for _, directoryUser := range directoryUsers {
		email := normalizeEmail(directoryUser.Email)
		if email == "" {
			continue
		}

		// Known by either key: an account whose address changed upstream is
		// already matched by its identifier and must not be created twice.
		if knownEmails[email] || (directoryUser.ID != "" && knownIDs[directoryUser.ID]) {
			continue
		}

		// Nor somebody the directory has switched off, who could not sign in to
		// the account and would stand in the list here as in use. Switched on
		// again, the next run brings them in.
		if directoryUser.Disabled {
			continue
		}

		// Known from here on, including to this loop.
		//
		// The two maps are built once from the local accounts, and nothing told
		// them about the accounts this run had just made. A directory answer
		// holding the same person twice - a search matching an entry in two
		// organisational units, a filter joining a group membership - therefore
		// reached the save twice, and the second was refused as a duplicate
		// address. That error aborted the whole run, after some accounts had been
		// created and before any deletion had been made, and it reported "a user
		// with that email already exists", which reads as a problem with the
		// address rather than with the answer.
		knownEmails[email] = true

		if directoryUser.ID != "" {
			knownIDs[directoryUser.ID] = true
		}

		if dryRun {
			report.Created = append(report.Created, email)

			continue
		}

		roles, resolved := arrivals[directoryUser.Role]
		if !resolved {
			var err error

			roles, err = rolesForArrival(ctx, s.roles, directoryUser.Role, s.defaultRoles)
			if err != nil {
				return err
			}

			arrivals[directoryUser.Role] = roles
		}

		name := directoryUser.Name
		if name == "" {
			name = email
		}

		account := &model.User{Name: name, Email: email, IsExternal: true, ExternalID: directoryUser.ID}
		account.HoldRoles(domainservice.RoleIDsOf(roles))

		if _, err := s.users.Save(ctx, account); err != nil {
			return err
		}

		// After the write, not before it. Recording an account as created and
		// then failing to create it is the report saying something that did not
		// happen - and this report is what a caller logs and what the screen shows.
		report.Created = append(report.Created, email)

		s.count(ctx, MetricDirectoryAccounts, "action", "created")
	}

	return nil
}

// deleteRatio is the administered safety limit, or the configured one.
func (s *LDAPSyncService) deleteRatio(ctx context.Context) float64 {
	if s.limits == nil {
		return s.maxDeleteRatio
	}

	return s.limits.Limits(ctx).LDAPSyncMaxDeleteRatio
}

// WithLimits attaches the administered limits.
func (s *LDAPSyncService) WithLimits(limits *LimitsProvider) *LDAPSyncService {
	s.limits = limits

	return s
}
