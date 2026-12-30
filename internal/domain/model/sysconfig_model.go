package model

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ConfigType is what kind of value a configuration option holds, which decides
// how a value is checked, stored and offered for change.
type ConfigType string

// The kinds of value an option holds: a line of text, a switch, a calendar by
// its id - kept as text, and empty for none - one of the values it offers, a
// whole number, or an address of the web for each language that has one.
const (
	ConfigString    ConfigType = "string"
	ConfigBool      ConfigType = "bool"
	ConfigCalendar  ConfigType = "calendar"
	ConfigChoice    ConfigType = "choice"
	ConfigNumber    ConfigType = "number"
	ConfigAddresses ConfigType = "addresses"
)

// ConfigAccess says who may read an option, QubitDesk's distinction: an external
// one every account signed in, because a screen shows it, an internal one only
// whoever may change the installation's settings, because it says how the
// installation works rather than what anybody sees.
type ConfigAccess string

// The two readerships an option can have.
const (
	ConfigExternal ConfigAccess = "external"
	ConfigInternal ConfigAccess = "internal"
)

// SysConfigPrefix is what an option's name is stored under in the settings
// table, so that no option can take the key of a setting of another kind.
const SysConfigPrefix = "sysconfig."

// ConfigOption is one option of the system configuration. It is defined here
// with its default, and an installation stores only the options it changed, so
// an option nobody touched follows the default of whichever version is running.
//
// Description is the English the page falls back to; the page looks the
// sentence up as "sysconfig." followed by the name.
type ConfigOption struct {
	Name        string
	Group       string
	Description string
	Type        ConfigType
	Access      ConfigAccess
	Default     string

	// MaxLength bounds a text, and each of an option's addresses; Choices are what
	// a choice is made among, and Least and Most what a number lies between, both
	// included.
	MaxLength   int
	Choices     []string
	Least, Most int
}

// The options, under names of the form Area::Option, which is how a help desk's
// administrators look for one.
const (
	ConfigTicketHook         = "Ticket::Hook"
	ConfigTicketHookDivider  = "Ticket::HookDivider"
	ConfigTicketUnlockOnMove = "Ticket::UnlockOnMove"

	// ConfigTicketResponsibleAutoSet makes whoever is made a ticket's owner by
	// hand its responsible agent too, while it has none.
	ConfigTicketResponsibleAutoSet = "Ticket::ResponsibleAutoSet"

	// ConfigTicketQueueDefault names the team a ticket is opened in when nobody
	// says where: the API takes it for a ticket that names none, and the ticket
	// form offers it first.
	ConfigTicketQueueDefault = "Ticket::Queue::Default"

	ConfigAssetHook  = "Asset::Hook"
	ConfigFAQHook    = "FAQ::Hook"
	ConfigChangeHook = "Change::Hook"

	// ConfigTimeWorkingHours names the calendar the installation works in, under
	// the name QubitDesk gives its main calendar's working hours: a queue's unlock
	// time is counted in it, and so is a service level that names no calendar of
	// its own - around the clock while none is named, as a fresh installation
	// ships.
	ConfigTimeWorkingHours = "TimeWorkingHours"

	ConfigPDFPageSize = "PDF::PageSize"
	ConfigPDFMaxPages = "PDF::MaxPages"

	// The manuals the help leads to: the agents', that of whoever sets the
	// installation up, and the customers'.
	ConfigHelpUserManual   = "Help::UserManual"
	ConfigHelpAdminManual  = "Help::AdminManual"
	ConfigHelpPortalManual = "Help::PortalManual"
)

// ConfigOptions are every option there is, in the order a list shows them.
//
// An option goes in here together with the code that reads it: one nothing
// reads is a setting that does nothing, which is worse than none, because
// somebody changes it and believes it took.
func ConfigOptions() []ConfigOption {
	return []ConfigOption{
		{
			Name: ConfigTicketHook, Group: "Ticket", Type: ConfigString, Access: ConfigExternal,
			Default: "Ticket#", MaxLength: 20,
			Description: "The word written before a ticket's number, as in Ticket#2026111500000001 - " +
				"Call# or Case# where that is what the installation calls a ticket.",
		},
		{
			Name: ConfigTicketHookDivider, Group: "Ticket", Type: ConfigString, Access: ConfigExternal,
			Default: "", MaxLength: 5,
			Description: "What stands between that word and the number: nothing, or a colon and a space.",
		},
		{
			Name: ConfigTicketUnlockOnMove, Group: "Ticket", Type: ConfigBool, Access: ConfigInternal,
			Default: "true",
			Description: "Moving a ticket to another team releases its lock, so that the agents of the team " +
				"it arrives in can take it up.",
		},
		{
			Name: ConfigTicketResponsibleAutoSet, Group: "Ticket", Type: ConfigBool, Access: ConfigInternal,
			Default: "true",
			Description: "Whoever is made a ticket's owner by hand becomes its responsible agent too, while it " +
				"has none - not by the automation, the mail or the API.",
		},
		{
			Name: ConfigTicketQueueDefault, Group: "Ticket", Type: ConfigString, Access: ConfigExternal,
			Default: "Service Desk", MaxLength: 255,
			Description: "The team a ticket is opened in when nobody says where - through the API, and the one " +
				"the ticket form offers first. Named as the team is; a name no team has leaves the team to be chosen.",
		},
		{
			Name: ConfigAssetHook, Group: "Asset", Type: ConfigString, Access: ConfigExternal,
			Default: "A#", MaxLength: 20,
			Description: "The word written before an asset's number, as in A#00000012.",
		},
		{
			Name: ConfigFAQHook, Group: "FAQ", Type: ConfigString, Access: ConfigExternal,
			Default: "FAQ#", MaxLength: 20,
			Description: "The word written before an FAQ article's number, as in FAQ#00000012.",
		},
		{
			Name: ConfigChangeHook, Group: "Change", Type: ConfigString, Access: ConfigExternal,
			Default: "Change#", MaxLength: 20,
			Description: "The word written before a change's number, as in Change#2026111500000001.",
		},
		{
			Name: ConfigTimeWorkingHours, Group: "Framework", Type: ConfigCalendar, Access: ConfigInternal,
			Description: "The calendar the installation works in: a team's unlock time is counted in it, and so " +
				"is an SLA that names no calendar of its own. Around the clock while none is named.",
		},
		{
			Name: ConfigPDFPageSize, Group: "PDF", Type: ConfigChoice, Access: ConfigInternal,
			Default: "A4", Choices: []string{"A3", "A4", "A5", "Legal", "Letter"},
			Description: "The paper a ticket is printed on.",
		},
		{
			Name: ConfigPDFMaxPages, Group: "PDF", Type: ConfigNumber, Access: ConfigInternal,
			Default: "100", Least: 1, Most: 1000,
			Description: "How many pages a print has at the most. A longer one ends there, and its last page says so.",
		},
		{
			Name: ConfigHelpUserManual, Group: "Help", Type: ConfigAddresses, Access: ConfigExternal,
			Default: `{"en":"https://github.com/dennis-dko/qubitdesk/blob/main/doc/feature.md"}`, MaxLength: 500,
			Description: "The agents' manual, an address for each language it is written in. The help leads " +
				"there, in the reader's language or else in English.",
		},
		{
			Name: ConfigHelpAdminManual, Group: "Help", Type: ConfigAddresses, Access: ConfigExternal,
			Default: `{"en":"https://github.com/dennis-dko/qubitdesk/blob/main/deploy/OPERATION.md"}`, MaxLength: 500,
			Description: "The manual for whoever sets the installation up and runs it, an address for each " +
				"language it is written in. The help leads there, as it does to the agents' manual.",
		},
		{
			Name: ConfigHelpPortalManual, Group: "Help", Type: ConfigAddresses, Access: ConfigExternal,
			Default: "{}", MaxLength: 500,
			Description: "The manual for the customers in the portal, an address for each language it is written " +
				"in. The help leads customers and agents there, and names none while there is no address.",
		},
	}
}

// ConfigOptionNamed is the option of that name, if there is one.
func ConfigOptionNamed(name string) (ConfigOption, bool) {
	for _, option := range ConfigOptions() {
		if option.Name == name {
			return option, true
		}
	}

	return ConfigOption{}, false
}

// Canonical is a value sent for the option in the form it is stored in, or
// false for one the option cannot hold: text longer than allowed, text across
// lines, or anything but text; anything but true or false for a switch; for a
// calendar, anything but a whole number above nought, as a number or as text,
// or nothing at all for none; a choice that is not offered; a number that is
// not whole or out of its bounds; an address that is not one of the web, or is
// for a language the interface does not speak. Text is not trimmed, because a
// space can be the point - a colon and a space.
func (o ConfigOption) Canonical(value any) (string, bool) {
	switch o.Type {
	case ConfigAddresses:
		return o.addressesByLanguage(value)
	case ConfigCalendar:
		return calendarID(value)
	case ConfigChoice:
		chosen, ok := value.(string)
		if !ok || !slices.Contains(o.Choices, chosen) {
			return "", false
		}

		return chosen, true
	case ConfigNumber:
		number, ok := value.(float64)
		if !ok || number < float64(o.Least) || number > float64(o.Most) || number != float64(int(number)) {
			return "", false
		}

		return strconv.Itoa(int(number)), true
	case ConfigString:
		text, ok := value.(string)
		if !ok || utf8.RuneCountInString(text) > o.MaxLength || strings.ContainsAny(text, "\r\n") {
			return "", false
		}

		return text, true
	case ConfigBool:
		flag, ok := value.(bool)
		if !ok {
			return "", false
		}

		return strconv.FormatBool(flag), true
	}

	return "", false
}

// Typed is a stored value in the option's own type, as the API hands it out: a
// switch as true or false, a calendar as its id or null for none, a number as
// one, addresses by their language, text and a choice as they are.
func (o ConfigOption) Typed(stored string) any {
	switch o.Type {
	case ConfigAddresses:
		var addresses map[string]string
		if err := json.Unmarshal([]byte(stored), &addresses); err != nil {
			return nil
		}

		return addresses
	case ConfigBool:
		return stored == "true"
	case ConfigNumber:
		number, err := strconv.Atoi(stored)
		if err != nil {
			return nil
		}

		return number
	case ConfigCalendar:
		id, err := strconv.ParseUint(stored, 10, 0)
		if err != nil {
			return nil
		}

		return uint(id)
	}

	return stored
}

// addressesByLanguage is an address for each language as the option keeps them, an
// object in the order of the languages, so that addresses equal to the default are
// stored as it is written. One left empty is none, which is how a form takes one away.
func (o ConfigOption) addressesByLanguage(value any) (string, bool) {
	sent, ok := value.(map[string]any)
	if !ok {
		return "", false
	}

	kept := make(map[string]string, len(sent))

	for language, entry := range sent {
		address, ok := entry.(string)
		if !ok || !IsSupportedLanguage(language) {
			return "", false
		}

		if address = strings.TrimSpace(address); address == "" {
			continue
		}

		if TooLong(address, o.MaxLength) || !IsWebAddress(address) {
			return "", false
		}

		kept[language] = address
	}

	stored, err := json.Marshal(kept)

	return string(stored), err == nil
}

// calendarID is a calendar named by its id as the option keeps it: a JSON
// number or the same as text, whole and above nought, or nothing for none.
func calendarID(value any) (string, bool) {
	switch sent := value.(type) {
	case nil:
		return "", true
	case float64:
		if sent < 1 || sent != float64(uint64(sent)) {
			return "", false
		}

		return strconv.FormatUint(uint64(sent), 10), true
	case string:
		if sent == "" {
			return "", true
		}

		id, err := strconv.ParseUint(sent, 10, 0)
		if err != nil || id == 0 {
			return "", false
		}

		return strconv.FormatUint(id, 10), true
	}

	return "", false
}
