package web_test

import (
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/security"
)

// Every limit the form can set is one the server describes.
//
// The card shows two things about each field beside the box: what is currently
// in force, and - as the placeholder - what the configuration file supplies if
// the box is left empty. Both come from OperationalLimits, which is the same type
// on the wire for the effective values and the defaults.
//
// A field with a box and no entry in that type gets neither. sessionIdleMinutes
// was exactly that: in model.Limits, in the markup, in the list the form saves
// from, and missing from the wire - so it alone had an empty placeholder, saying
// nothing about what leaving it blank would do, and the "Currently in force" line
// named the other five.
//
// Checked in both directions. A limit the server sends and the form has no box
// for is the same disagreement seen from the other side.
func TestEveryOperationalLimitTravelsBothWays(t *testing.T) {
	js := asset(t, "/app.js")
	source := readSource(t, filepath.Join("..", "api", "v1", "rest", "settings_operational.go"))

	list := regexp.MustCompile(`(?s)const OPERATIONAL_FIELDS = \[(.*?)\];`).
		FindStringSubmatch(js)
	if list == nil {
		t.Fatal("app.js no longer declares OPERATIONAL_FIELDS; this test is reading nothing")
	}

	inForm := map[string]bool{}

	for _, match := range regexp.MustCompile(`'([a-zA-Z]+)'`).
		FindAllStringSubmatch(list[1], -1) {
		inForm[match[1]] = true
	}

	block := regexp.MustCompile(`(?s)type OperationalLimits struct \{(.*?)\n\}`).
		FindStringSubmatch(source)
	if block == nil {
		t.Fatal("settings_operational.go no longer declares OperationalLimits")
	}

	onWire := map[string]bool{}

	for _, match := range regexp.MustCompile(`json:"([a-zA-Z]+)"`).
		FindAllStringSubmatch(block[1], -1) {
		onWire[match[1]] = true
	}

	// Only against a pattern that has stopped matching. A short wire list is the
	// defect this exists for, so counting it here would report the finding as a
	// broken test - which is how the first version of this hid it.
	if len(inForm) < 5 {
		t.Fatalf("read %d fields out of OPERATIONAL_FIELDS, which is fewer than the "+
			"five limits this card has: %v", len(inForm), sorted(inForm))
	}

	if len(onWire) == 0 {
		t.Fatal("read no json tags out of OperationalLimits; the pattern has stopped " +
			"matching")
	}

	for _, field := range sorted(inForm) {
		if onWire[field] {
			continue
		}

		t.Errorf("the form can set %s and OperationalLimits does not carry it, so "+
			"that box has no placeholder saying what leaving it empty will do, and "+
			"the line naming what is in force cannot name it", field)
	}

	for _, field := range sorted(onWire) {
		if inForm[field] {
			continue
		}

		t.Errorf("the server sends %s among the limits and the form has no box for "+
			"it, so it can be read and never changed here", field)
	}
}

// sorted returns the keys of a set, in a fixed order so a failure reads the same
// way twice.
func sorted(set map[string]bool) []string {
	out := make([]string, 0, len(set))

	for key := range set {
		out = append(out, key)
	}

	sort.Strings(out)

	return out
}

// A field's maxlength is what the server enforces, and not only what the form
// suggests.
//
// Every one of these was a number in the markup alone. The API took whatever it
// was sent, which makes a maxlength a hint to whoever fills in the form and no
// limit at all to whoever calls the endpoint - and the title and the banner are
// read by everybody who opens the sign-in page, before there is a session.
//
// Both directions matter. A markup limit above the server's is a form that lets
// somebody type a title, press Save and be told the title is invalid; one below
// it is a limit nobody can reach, which is the kind of number that stays wrong
// because nothing ever trips over it.
//
// Each field is named by its form as well as its name, because a name is not
// unique on the page. This read the first field of each name in the document
// until the tickets put a title of 255 characters in front of the header's
// title of 80 - at which point the header's was no longer checked at all, and
// nothing said so.
func TestTheFormLimitsAreTheOnesTheServerEnforces(t *testing.T) {
	fields := map[string]markupField{}
	for _, field := range markupFields(t) {
		if field.inForm {
			fields[field.form+"/"+field.attributes["name"]] = field
		}
	}

	for key, limit := range map[string]int{
		"form-branding/title":       model.MaxTitleLength,
		"form-branding/tabTitle":    model.MaxTabTitleLength,
		"form-branding/banner":      model.MaxBannerLength,
		"form-branding/footerText":  model.MaxFooterTextLength,
		"form-branding/legalNotice": model.MaxLegalNoticeLength,
		"form-branding/companyName": model.MaxCompanyNameLength,
		"form-maintenance/message":  model.MaintenanceMessageLimit,

		// The account form bounded the name and not the address beside it, and
		// the server bounds both - so a long name was caught while typing and a
		// long address only on pressing Save.
		"form-user/email": model.MaxEmailLength,

		// The form took 120 characters and the server any number, while an
		// expression listing every minute of an hour is about 170.
		"form-sync-schedule/syncSchedule": model.MaxScheduleLength,
		// bcrypt takes 72 bytes and the server refuses one more, while both forms
		// that set a password took any length and said so only on pressing Save.
		"form-user/password":        security.MaxPasswordLength,
		"form-password/newPassword": security.MaxPasswordLength,
		// Bounded nowhere: an address of any length was stored and sent to every
		// screen's footer.
		"form-branding/companyUrl": model.MaxCompanyURLLength,

		"form-ticket/title":    model.MaxTicketTitleLength,
		"form-article/subject": model.MaxTicketTitleLength,

		"form-organisation/name":       model.MaxNameLength,
		"form-organisation/number":     model.MaxOrganisationNumberLength,
		"form-organisation/url":        model.MaxURLLength,
		"form-organisation/street":     model.MaxPlaceLength,
		"form-organisation/postalCode": model.MaxPostalCodeLength,
		"form-organisation/city":       model.MaxPlaceLength,
		"form-organisation/country":    model.MaxPlaceLength,
		"form-organisation/note":       model.MaxDescriptionLength,
		// A domain a line, as many as an organisation names.
		"form-organisation/domains": model.MaxOrganisationDomains * (model.MaxDomainPatternLength + 1),
		"form-contact/title":        model.MaxPersonTitleLength,
		"form-contact/firstName":    model.MaxNameLength,
		"form-contact/lastName":     model.MaxNameLength,
		"form-contact/email":        model.MaxEmailLength,
		"form-contact/otherEmails":  model.MaxOtherEmails * (model.MaxEmailLength + 1),
		"form-contact/phone":        model.MaxPhoneLength,
		"form-contact/mobile":       model.MaxPhoneLength,
		"form-contact/fax":          model.MaxPhoneLength,
		"form-contact/street":       model.MaxPlaceLength,
		"form-contact/postalCode":   model.MaxPostalCodeLength,
		"form-contact/city":         model.MaxPlaceLength,
		"form-contact/country":      model.MaxPlaceLength,
		"form-contact/note":         model.MaxDescriptionLength,

		"form-mailoauth/name":     model.MaxCatalogNameLength,
		"form-mailoauth/authUrl":  model.MaxOAuthURLLength,
		"form-mailoauth/tokenUrl": model.MaxOAuthURLLength,
		"form-mailoauth/clientId": model.MaxOAuthClientLength,
		"form-mailoauth/scope":    model.MaxOAuthScopeLength,

		"form-macro/name":        model.MaxCatalogNameLength,
		"form-macro/description": model.MaxDescriptionLength,
		"form-plan/name":         model.MaxCatalogNameLength,
		"form-plan/description":  model.MaxDescriptionLength,
		"form-job/name":          model.MaxCatalogNameLength,
		"form-job/description":   model.MaxDescriptionLength,

		"form-notification/name":        model.MaxCatalogNameLength,
		"form-notification/description": model.MaxDescriptionLength,

		"form-template/name":    model.MaxNameLength,
		"form-template/subject": model.MaxTicketTitleLength,
		"form-template/body":    model.MaxTemplateBodyLength,

		"form-faq-article/title":        model.MaxTicketTitleLength,
		"form-faq-article/keywords":     model.MaxNameLength,
		"form-faq-article/body":         model.MaxFAQBodyLength,
		"form-faq-category/name":        model.MaxNameLength,
		"form-faq-category/description": model.MaxDescriptionLength,

		"form-itsmchange/title":         model.MaxChangeTitleLength,
		"form-itsmchange/description":   model.MaxChangeTextLength,
		"form-itsmchange/justification": model.MaxChangeTextLength,
		"form-workorder/title":          model.MaxChangeTitleLength,
		"form-workorder/instruction":    model.MaxChangeTextLength,
		"form-workorder/report":         model.MaxChangeTextLength,
	} {
		t.Run(key, func(t *testing.T) {
			field, found := fields[key]
			if !found {
				t.Fatalf("there is no field %s; this case is checking nothing", key)
			}

			raw, bounded := field.attributes["maxlength"]
			if !bounded {
				t.Fatalf("%s has no maxlength, so the form offers to type what the server will refuse", key)
			}

			written, err := strconv.Atoi(raw)
			if err != nil {
				t.Fatalf("maxlength %q is not a number", raw)
			}

			if written != limit {
				t.Errorf("the form allows %d characters and the server allows %d", written, limit)
			}
		})
	}
}

// A form that adds rows stops where the server does.
//
// The macro form adds a step at a time and the job form a macro at a time, and
// a row past the server's bound would be filled in and then refused with the
// whole record on Save. The bound is a constant in the script, because the form
// needs it before it has asked the server anything, and this holds the constant
// to the model.
func TestTheRowsAFormAddsStopWhereTheServerDoes(t *testing.T) {
	js := asset(t, "/app.js")

	for name, limit := range map[string]int{
		"MAX_MACRO_STEPS": model.MaxMacroActions,
		"MAX_JOB_MACROS":  model.MaxJobMacros,

		"MAX_MAIL_CONDITIONS": model.MaxMailFilterConditions,
	} {
		found := regexp.MustCompile(`const ` + name + ` = (\d+);`).FindStringSubmatch(js)
		if found == nil {
			t.Errorf("app.js does not declare %s", name)

			continue
		}

		if written, _ := strconv.Atoi(found[1]); written != limit {
			t.Errorf("%s is %d and the server keeps %d", name, written, limit)
		}
	}
}

// The shortest password the forms take is the shortest the server hashes. The
// longest was held to bcrypt's limit above while the shortest was the same
// number written in three places nothing compared - both forms' minlength and
// the account form's reset in app.js - so raising the server's would have left
// them taking a password the server then refused, which is the drift the test
// above was written against, in the other direction.
func TestThePasswordFormsAskForTheLengthTheServerDoes(t *testing.T) {
	html := asset(t, "/")
	want := strconv.Itoa(security.MinPasswordLength)

	for _, field := range []string{"password", "newPassword"} {
		match := regexp.MustCompile(`name="` + field + `"[^>]*minlength="(\d+)"`).FindStringSubmatch(html)
		if match == nil {
			t.Errorf("the %s field sets no minlength, so the form takes what the server refuses", field)

			continue
		}

		if match[1] != want {
			t.Errorf("the %s field asks for %s characters and the server for %s", field, match[1], want)
		}
	}

	match := regexp.MustCompile(`const MIN_PASSWORD_LENGTH = (\d+);`).FindStringSubmatch(asset(t, "/app.js"))
	if match == nil {
		t.Fatal("app.js no longer declares MIN_PASSWORD_LENGTH, so this test reads nothing there")
	}

	if match[1] != want {
		t.Errorf("app.js asks for %s characters and the server for %s", match[1], want)
	}
}
