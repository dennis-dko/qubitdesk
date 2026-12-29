package sqldb_test

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// customerStores are where organisations and contacts are kept.
type customerStores struct {
	organisations repository.OrganisationRepository
	contacts      repository.ContactRepository
}

// bothCustomerStores are the database and the store the services' own cases read, which
// are held to the same answers.
func bothCustomerStores(t *testing.T) map[string]customerStores {
	t.Helper()

	db := newTestDB(t)
	organisations, contacts := memory.NewOrganisationRepository(), memory.NewContactRepository()

	contacts.KnowOrganisations(organisations)

	return map[string]customerStores{
		"the database": {
			sqldb.NewOrganisationRepository(db, sqldb.DialectSQLite), sqldb.NewContactRepository(db, sqldb.DialectSQLite),
		},
		"memory": {organisations, contacts},
	}
}

// organisation keeps an organisation and answers its id.
func (stores customerStores) organisation(t *testing.T, organisation model.Organisation) uint {
	t.Helper()

	organisation.Valid, organisation.CreatedAt = !organisation.InvalidForNow, time.Now().UTC()

	kept, err := stores.organisations.Save(context.Background(), &organisation)
	if err != nil {
		t.Fatalf("keep %s: %v", organisation.Name, err)
	}

	return kept.ID
}

// contact keeps a contact of the organisations, the first of them its primary, and
// answers its id.
func (stores customerStores) contact(t *testing.T, contact model.Contact, organisations ...uint) uint {
	t.Helper()

	contact.Name = contact.FirstName + " " + contact.LastName
	contact.CreatedAt = time.Now().UTC()
	contact.OrganisationIDs = organisations

	if len(organisations) > 0 {
		contact.OrganisationID = &organisations[0]
	}

	kept, err := stores.contacts.Save(context.Background(), &contact)
	if err != nil {
		t.Fatalf("keep %s: %v", contact.Name, err)
	}

	return kept.ID
}

// organisationsListed and contactsListed are the names a listing answers, in its order,
// with a page of fifty where the filter names none; how many it says there are is
// compared with the names on such a page.
func (stores customerStores) organisationsListed(t *testing.T, filter repository.CustomerFilter) []string {
	t.Helper()

	found, total, err := stores.organisations.List(context.Background(), paged(filter))

	return namesListed(t, filter, found, total, err, func(o *model.Organisation) string { return o.Name })
}

func (stores customerStores) contactsListed(t *testing.T, filter repository.CustomerFilter) []string {
	t.Helper()

	found, total, err := stores.contacts.List(context.Background(), paged(filter))

	return namesListed(t, filter, found, total, err, func(c *model.Contact) string { return c.Name })
}

func paged(filter repository.CustomerFilter) repository.CustomerFilter {
	filter.Limit = cmp.Or(filter.Limit, 50)

	return filter
}

func namesListed[T any](
	t *testing.T,
	filter repository.CustomerFilter,
	found []*T,
	total uint,
	err error,
	nameOf func(*T) string,
) []string {
	t.Helper()

	if err != nil {
		t.Fatalf("list %+v: %v", filter, err)
	}

	if filter.Limit == 0 && total != uint(len(found)) {
		t.Errorf("%+v lists %d and counts %d", filter, len(found), total)
	}

	names := make([]string, 0, len(found))
	for _, entry := range found {
		names = append(names, nameOf(entry))
	}

	return names
}

// A search of the organisations finds every word by itself, in the name, the number, the
// website and wherever the organisation is; one of the names alone finds a word in the
// name and the number, and nothing by the rest.
func TestOrganisationsAreFoundByEveryWordTheySay(t *testing.T) {
	for name, stores := range bothCustomerStores(t) {
		t.Run(name, func(t *testing.T) {
			stores.organisation(t, model.Organisation{Name: "Nordwind Logistik", Number: "K-100", URL: "https://nordwind.example",
				Street: "Am Hafen 4", PostalCode: "20457", City: "Hamburg", Country: "Germany", Note: "a secret"})
			doctors := stores.organisation(t, model.Organisation{Name: "Hamburger Ärztehaus", Number: "K-200", City: "Altona"})
			resting := stores.organisation(t, model.Organisation{Name: "Resting", City: "Hamburg", InvalidForNow: true})

			for _, search := range []struct {
				words     []string
				namesOnly bool
				want      []string
			}{
				{words: nil, want: []string{"Hamburger Ärztehaus", "Nordwind Logistik", "Resting"}},
				{words: []string{"LOGISTIK", "nord"}, want: []string{"Nordwind Logistik"}},
				{words: []string{"k-100"}, want: []string{"Nordwind Logistik"}},
				{words: []string{"wind.example"}, want: []string{"Nordwind Logistik"}},
				{words: []string{"am", "hafen"}, want: []string{"Nordwind Logistik"}},
				{words: []string{"20457"}, want: []string{"Nordwind Logistik"}},
				{words: []string{"germany"}, want: []string{"Nordwind Logistik"}},
				{words: []string{"ÄRZTE*US"}, want: []string{"Hamburger Ärztehaus"}},
				{words: []string{"nordwind", "altona"}, want: []string{}},
				{words: []string{"secret"}, want: []string{}},
				{words: []string{"_"}, want: []string{}},
				// The one the name says it of stands before those that are in Hamburg.
				{words: []string{"hamburg"}, want: []string{"Hamburger Ärztehaus", "Nordwind Logistik", "Resting"}},
				{words: []string{"hamburg"}, namesOnly: true, want: []string{"Hamburger Ärztehaus"}},
				{words: []string{"k-100"}, namesOnly: true, want: []string{"Nordwind Logistik"}},
				{words: []string{"germany"}, namesOnly: true, want: []string{}},
			} {
				got := stores.organisationsListed(t, repository.CustomerFilter{Words: search.words, NamesOnly: search.namesOnly})
				if !slices.Equal(got, search.want) {
					t.Errorf("%q, the names alone %t, finds %q, want %q", search.words, search.namesOnly, got, search.want)
				}
			}

			if got := stores.organisationsListed(t, repository.CustomerFilter{ValidOnly: true}); len(got) != 2 {
				t.Errorf("the organisations still offered are %q", got)
			}

			named := repository.CustomerFilter{IDs: []uint{resting, doctors}}
			if got, want := stores.organisationsListed(t, named), []string{"Hamburger Ärztehaus", "Resting"}; !slices.Equal(got, want) {
				t.Errorf("the organisations asked for by their ids are %q, want %q", got, want)
			}

			named.Words = []string{"altona"}
			if got, want := stores.organisationsListed(t, named), []string{"Hamburger Ärztehaus"}; !slices.Equal(got, want) {
				t.Errorf("those of them in Altona are %q, want %q", got, want)
			}
		})
	}
}

// A search of the contacts finds every word by itself, in whatever order they were
// typed: in the title and the name, any address, the telephones, wherever the contact is
// written to, the note, and the name and the number of any organisation they belong to.
// Those whose name says every word stand first, because whoever types a name looks for it.
func TestContactsAreFoundByEveryWordTheySay(t *testing.T) {
	for name, stores := range bothCustomerStores(t) {
		t.Run(name, func(t *testing.T) {
			works := stores.organisation(t, model.Organisation{Name: "Fischer Werke", Number: "K-100", City: "Husum"})
			acme := stores.organisation(t, model.Organisation{Name: "Acme", Number: "K-200", Country: "Austria"})

			stores.contact(t, model.Contact{Title: "Dr.", FirstName: "Tom", LastName: "Fischer", Email: "tom@acme.example",
				OtherEmails: []string{"post@private.example"}, Phone: "+49 40 111", Mobile: "+49 170 222", Fax: "+49 40 333",
				Street: "Elbchaussee 9", PostalCode: "22763", City: "Altona", Country: "Germany", Note: "Calls back in the evening",
				Valid: true}, acme)
			ann := stores.contact(t, model.Contact{FirstName: "Ann", LastName: "Zander", Valid: true}, works, acme)
			carl := stores.contact(t, model.Contact{FirstName: "Carl", LastName: "Öztürk", City: "Husum"})

			for _, search := range []struct {
				words     []string
				namesOnly bool
				want      []string
			}{
				{words: nil, want: []string{"Ann Zander", "Carl Öztürk", "Tom Fischer"}},
				{words: []string{"Fischer", "Tom"}, want: []string{"Tom Fischer"}},
				// Ann belongs to the Fischer Werke.
				{words: []string{"fischer"}, want: []string{"Tom Fischer", "Ann Zander"}},
				{words: []string{"dr."}, want: []string{"Tom Fischer"}},
				{words: []string{"tom@acme"}, want: []string{"Tom Fischer"}},
				{words: []string{"PRIVATE.example"}, want: []string{"Tom Fischer"}},
				{words: []string{"111"}, want: []string{"Tom Fischer"}},
				{words: []string{"222"}, want: []string{"Tom Fischer"}},
				{words: []string{"333"}, want: []string{"Tom Fischer"}},
				{words: []string{"elb*9"}, want: []string{"Tom Fischer"}},
				{words: []string{"22763"}, want: []string{"Tom Fischer"}},
				{words: []string{"altona", "tom"}, want: []string{"Tom Fischer"}},
				{words: []string{"germany"}, want: []string{"Tom Fischer"}},
				{words: []string{"evening"}, want: []string{"Tom Fischer"}},
				{words: []string{"k-100"}, want: []string{"Ann Zander"}},
				{words: []string{"öZTÜRK"}, want: []string{"Carl Öztürk"}},
				// Where an organisation is says nothing about where its people are.
				{words: []string{"husum"}, want: []string{"Carl Öztürk"}},
				{words: []string{"tom", "k-100"}, want: []string{}},
				{words: []string{"%"}, want: []string{}},
				{words: []string{"fischer"}, namesOnly: true, want: []string{"Tom Fischer"}},
				{words: []string{"tom", "private"}, namesOnly: true, want: []string{"Tom Fischer"}},
				{words: []string{"evening"}, namesOnly: true, want: []string{}},
				{words: []string{"111"}, namesOnly: true, want: []string{}},
				{words: []string{"k-100"}, namesOnly: true, want: []string{}},
			} {
				got := stores.contactsListed(t, repository.CustomerFilter{Words: search.words, NamesOnly: search.namesOnly})
				if !slices.Equal(got, search.want) {
					t.Errorf("%q, the names alone %t, finds %q, want %q", search.words, search.namesOnly, got, search.want)
				}
			}

			for _, belonging := range []struct {
				words []string
				want  []string
			}{
				{[]string{"fischer"}, []string{"Ann Zander"}},
				{[]string{"husum"}, []string{"Ann Zander"}},
				{[]string{"austria", "acme"}, []string{"Ann Zander", "Tom Fischer"}},
				{[]string{"*"}, []string{"Ann Zander", "Tom Fischer"}},
				// Both organisations are Ann's, and neither says both words.
				{[]string{"husum", "austria"}, []string{}},
			} {
				got := stores.contactsListed(t, repository.CustomerFilter{OrganisationWords: belonging.words})
				if !slices.Equal(got, belonging.want) {
					t.Errorf("the contacts of the organisations %q finds are %q, want %q", belonging.words, got, belonging.want)
				}
			}

			for contact, want := range map[uint][]string{ann: {"Acme", "Fischer Werke"}, carl: {}} {
				if got := stores.organisationsListed(t, repository.CustomerFilter{ContactID: &contact}); !slices.Equal(got, want) {
					t.Errorf("the organisations of the contact %d are %q, want %q", contact, got, want)
				}
			}

			for says, narrowed := range map[string]struct {
				filter repository.CustomerFilter
				want   []string
			}{
				"of one organisation":              {repository.CustomerFilter{OrganisationIDs: []uint{works}}, []string{"Ann Zander"}},
				"of either organisation":           {repository.CustomerFilter{OrganisationIDs: []uint{works, acme}}, []string{"Ann Zander", "Tom Fischer"}},
				"still offered":                    {repository.CustomerFilter{ValidOnly: true}, []string{"Ann Zander", "Tom Fischer"}},
				"found among the organisations'":   {repository.CustomerFilter{Words: []string{"tom"}, OrganisationWords: []string{"acme"}}, []string{"Tom Fischer"}},
				"not among those of the other one": {repository.CustomerFilter{Words: []string{"tom"}, OrganisationIDs: []uint{works}}, []string{}},
				"asked for by their ids":           {repository.CustomerFilter{IDs: []uint{carl, ann}}, []string{"Ann Zander", "Carl Öztürk"}},
				"among those still offered":        {repository.CustomerFilter{IDs: []uint{carl, ann}, ValidOnly: true}, []string{"Ann Zander"}},
			} {
				if got := stores.contactsListed(t, narrowed.filter); !slices.Equal(got, narrowed.want) {
					t.Errorf("the contacts %s are %q, want %q", says, got, narrowed.want)
				}
			}
		})
	}
}

// A listing is ordered by any of what it shows, either way round. What has nothing there
// comes last both ways, and those alike in it by name, so that no page shuffles.
func TestCustomersAreOrderedByWhatTheListShows(t *testing.T) {
	ctx := context.Background()
	db := newTestDBWithKeys(t)
	stores := customerStores{
		sqldb.NewOrganisationRepository(db, sqldb.DialectSQLite), sqldb.NewContactRepository(db, sqldb.DialectSQLite),
	}

	acme := stores.organisation(t, model.Organisation{Name: "acme", Number: "3", Country: "Peru", City: "Lima"})
	zeppelin := stores.organisation(t, model.Organisation{Name: "Zeppelin", Number: "1", Street: "Seeweg", City: "Aachen",
		InvalidForNow: true})
	mill := stores.organisation(t, model.Organisation{Name: "Mill", Country: "Chile", Street: "Bergweg"})

	if _, err := db.ExecContext(ctx, "UPDATE organisations SET valid = ? WHERE id = ?", false, mill); err != nil {
		t.Fatal(err)
	}

	tom := stores.contact(t, model.Contact{FirstName: "Tom", LastName: "Fischer", Email: "tom@example.com", Phone: "1",
		Country: "Germany", City: "Berlin", Street: "Ahornweg", Valid: true}, acme)
	zander := stores.contact(t, model.Contact{FirstName: "Ann", LastName: "Zander", Email: "zander@example.com",
		Country: "Belgium", City: "Aachen", Street: "Birkenweg"}, zeppelin)
	stores.contact(t, model.Contact{FirstName: "Carl", LastName: "adler", Email: "carl@example.com", Phone: "3",
		Country: "Austria", Street: "Zeile", InvalidForNow: true})
	stores.contact(t, model.Contact{FirstName: "Ann", LastName: "Berg", Valid: true})

	// Tom signs in to the portal, and Ann Zander works here; each account hangs on the
	// contact that has its address.
	accounts, roles := sqldb.NewUserRepository(db, sqldb.DialectSQLite), sqldb.NewRoleRepository(db, sqldb.DialectSQLite)

	for _, signsIn := range []struct {
		name, email, role string
	}{
		{"Tom Fischer", "tom@example.com", model.RoleCustomer},
		{"Ann Zander", "zander@example.com", model.RoleTicketAgentBase},
	} {
		role, err := roles.GetByName(ctx, signsIn.role)
		if err != nil {
			t.Fatal(err)
		}

		account, err := accounts.Save(ctx, &model.User{Name: signsIn.name, Email: signsIn.email, RoleID: role.ID, PasswordHash: "x"})
		if err != nil {
			t.Fatalf("make %s an account: %v", signsIn.name, err)
		}

		if signsIn.role == model.RoleCustomer {
			if linked, err := stores.contacts.LinkAccount(ctx, tom, account.ID); err != nil || !linked {
				t.Fatalf("let Tom in to the portal: %t, %v", linked, err)
			}
		}
	}

	for id, works := range map[uint]bool{tom: false, zander: true} {
		if contact, err := stores.contacts.GetByID(ctx, id); err != nil || contact.WorksHere != works {
			t.Errorf("%+v, %v; want one who works here: %t", contact, err, works)
		}
	}

	type bothWays struct{ up, down []string }

	const annB, annZ, carl, tomF = "Ann Berg", "Ann Zander", "Carl adler", "Tom Fischer"

	contactOrders := map[repository.CustomerSortKey]bothWays{
		repository.CustomersByRelevance:    {[]string{annB, annZ, carl, tomF}, []string{tomF, carl, annZ, annB}},
		repository.CustomersByName:         {[]string{annB, annZ, carl, tomF}, []string{tomF, carl, annZ, annB}},
		repository.CustomersByFirstName:    {[]string{annB, annZ, carl, tomF}, []string{tomF, carl, annB, annZ}},
		repository.CustomersByLastName:     {[]string{carl, annB, tomF, annZ}, []string{annZ, tomF, annB, carl}},
		repository.CustomersByEmail:        {[]string{carl, tomF, annZ, annB}, []string{annZ, tomF, carl, annB}},
		repository.CustomersByOrganisation: {[]string{tomF, annZ, annB, carl}, []string{annZ, tomF, annB, carl}},
		repository.CustomersByPortal:       {[]string{tomF, annB, annZ, carl}, []string{annB, annZ, carl, tomF}},
		repository.CustomersByAgent:        {[]string{annZ, annB, carl, tomF}, []string{annB, carl, tomF, annZ}},
		repository.CustomersByPhone:        {[]string{tomF, carl, annB, annZ}, []string{carl, tomF, annB, annZ}},
		repository.CustomersByCountry:      {[]string{carl, annZ, tomF, annB}, []string{tomF, annZ, carl, annB}},
		repository.CustomersByCity:         {[]string{annZ, tomF, annB, carl}, []string{tomF, annZ, annB, carl}},
		repository.CustomersByStreet:       {[]string{tomF, annZ, carl, annB}, []string{carl, annZ, tomF, annB}},
		repository.CustomersByValidity:     {[]string{annB, tomF, carl, annZ}, []string{annZ, carl, annB, tomF}},
	}

	organisationOrders := map[repository.CustomerSortKey]bothWays{
		repository.CustomersByRelevance: {[]string{"acme", "Mill", "Zeppelin"}, []string{"Zeppelin", "Mill", "acme"}},
		repository.CustomersByName:      {[]string{"acme", "Mill", "Zeppelin"}, []string{"Zeppelin", "Mill", "acme"}},
		repository.CustomersByNumber:    {[]string{"Zeppelin", "acme", "Mill"}, []string{"acme", "Zeppelin", "Mill"}},
		repository.CustomersByCountry:   {[]string{"Mill", "acme", "Zeppelin"}, []string{"acme", "Mill", "Zeppelin"}},
		repository.CustomersByCity:      {[]string{"Zeppelin", "acme", "Mill"}, []string{"acme", "Zeppelin", "Mill"}},
		repository.CustomersByStreet:    {[]string{"Mill", "Zeppelin", "acme"}, []string{"Zeppelin", "Mill", "acme"}},
		repository.CustomersByValidity:  {[]string{"acme", "Zeppelin", "Mill"}, []string{"Mill", "Zeppelin", "acme"}},
	}

	for _, listing := range []struct {
		of     string
		keys   []repository.CustomerSortKey
		orders map[repository.CustomerSortKey]bothWays
		listed func(*testing.T, repository.CustomerFilter) []string
	}{
		{"contacts", repository.ContactSortKeys(), contactOrders, stores.contactsListed},
		{"organisations", repository.OrganisationSortKeys(), organisationOrders, stores.organisationsListed},
	} {
		if known := slices.Sorted(maps.Keys(listing.orders)); !slices.Equal(known, slices.Sorted(slices.Values(listing.keys))) {
			t.Errorf("the %s can be ordered by %q, and %q are tried", listing.of, listing.keys, known)
		}

		for by, want := range listing.orders {
			for _, way := range []struct {
				descending bool
				want       []string
			}{{false, want.up}, {true, want.down}} {
				order := repository.CustomerSort{By: by, Descending: way.descending}

				if got := listing.listed(t, repository.CustomerFilter{Sort: order}); !slices.Equal(got, way.want) {
					t.Errorf("the %s ordered by %q, descending %t, are %q, want %q", listing.of, by, way.descending, got, way.want)
				}
			}
		}
	}

	// Page by page they are the same, whichever page ends among those alike in it.
	var paged []string

	for page := range 4 {
		paged = append(paged, stores.contactsListed(t, repository.CustomerFilter{
			Sort: repository.CustomerSort{By: repository.CustomersByPhone, Descending: true}, Limit: 1, Page: page + 1})...)
	}

	if want := contactOrders[repository.CustomersByPhone].down; !slices.Equal(paged, want) {
		t.Errorf("a page at a time they are %q, want %q", paged, want)
	}
}

// The names of organisations are read by their ids in one go, one that is gone missing
// among them, and none where none is asked for.
func TestTheNamesOfOrganisationsAreReadByTheirIDs(t *testing.T) {
	for name, stores := range bothCustomerStores(t) {
		t.Run(name, func(t *testing.T) {
			acme := stores.organisation(t, model.Organisation{Name: "Acme"})
			mill := stores.organisation(t, model.Organisation{Name: "Mill"})
			stores.organisation(t, model.Organisation{Name: "Nobody's"})

			const gone = uint(9001)

			names, err := stores.organisations.Names(context.Background(), []uint{acme, mill, gone})
			if err != nil || !maps.Equal(names, map[uint]string{acme: "Acme", mill: "Mill"}) {
				t.Errorf("the names are %v, %v", names, err)
			}

			if names, err := stores.organisations.Names(context.Background(), nil); err != nil || len(names) != 0 {
				t.Errorf("no organisation is named %v, %v", names, err)
			}
		})
	}
}
