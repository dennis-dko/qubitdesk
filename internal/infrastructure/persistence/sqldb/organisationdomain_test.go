package sqldb_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// An organisation's domains are kept with it over the real tables: written and
// replaced with the organisation in one transaction, read back with it and
// with a page of them, one organisation's alone - the refusal naming whose,
// and the organisation saved with a domain refused not kept at all - offered
// only while the organisation is, and deleted with it.
func TestAnOrganisationsDomainsAreKeptWithIt(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	organisations := sqldb.NewOrganisationRepository(db, sqldb.DialectSQLite)
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)

	acme, err := organisations.Save(ctx, &model.Organisation{
		Name: "Acme", Domains: []string{"*.acme.example", "acme.example"}, Valid: true, CreatedAt: now,
	})
	if err != nil {
		t.Fatalf("save Acme with its domains: %v", err)
	}

	if !slices.Equal(acme.Domains, []string{"*.acme.example", "acme.example"}) {
		t.Errorf("Acme was read back with the domains %q", acme.Domains)
	}

	_, err = organisations.Save(ctx, &model.Organisation{
		Name: "Globex", Domains: []string{"globex.example", "acme.example"}, Valid: true, CreatedAt: now,
	})

	detail, ok := apperror.Detail(err)
	if !ok || detail.Code != "organisationDomainTaken" || !slices.Equal(detail.Values, []any{"acme.example", "Acme"}) {
		t.Fatalf("a second organisation naming acme.example answered %v, want organisationDomainTaken naming Acme", err)
	}

	page, total, err := organisations.List(ctx, repository.CustomerFilter{Limit: 10})
	if err != nil || total != 1 || page[0].Name != "Acme" {
		t.Fatalf("the organisation refused its domain was kept: %d organisations, %v", total, err)
	}

	if !slices.Equal(page[0].Domains, acme.Domains) {
		t.Errorf("a page of organisations reads Acme's domains as %q", page[0].Domains)
	}

	acme.Domains = []string{"acme.example", "acme-shop.example"}
	if _, err := organisations.Update(ctx, acme); err != nil {
		t.Fatalf("replace Acme's domains: %v", err)
	}

	globex, err := organisations.Save(ctx, &model.Organisation{
		Name: "Globex", Domains: []string{"*.acme.example"}, Valid: false, CreatedAt: now,
	})
	if err != nil {
		t.Fatalf("a domain Acme gave up was refused to Globex: %v", err)
	}

	offered, err := organisations.DomainsOffered(ctx)
	if err != nil {
		t.Fatalf("read the domains offered: %v", err)
	}

	want := map[string]uint{"acme.example": acme.ID, "acme-shop.example": acme.ID}
	if len(offered) != len(want) || offered["acme.example"] != acme.ID || offered["acme-shop.example"] != acme.ID {
		t.Errorf("the domains offered are %v, want %v - a retired organisation's none", offered, want)
	}

	if err := organisations.Delete(ctx, globex.ID); err != nil {
		t.Fatalf("delete Globex with its domain: %v", err)
	}

	var left int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM organisation_domains WHERE organisation_id = ?",
		globex.ID).Scan(&left); err != nil || left != 0 {
		t.Errorf("Globex's domains outlived it: %d rows, %v", left, err)
	}
}
