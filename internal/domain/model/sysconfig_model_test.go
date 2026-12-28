package model

import (
	"encoding/json"
	"maps"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Every option can hold its own default, fits the settings table's key, has a
// name a path can carry, and is the only option of that name.
func TestEveryConfigOptionIsWellFormed(t *testing.T) {
	plain := regexp.MustCompile(`^[A-Za-z][A-Za-z0-9:]*$`)
	seen := map[string]bool{}

	for _, option := range ConfigOptions() {
		if seen[option.Name] {
			t.Errorf("%s is defined twice", option.Name)
		}

		seen[option.Name] = true

		if !plain.MatchString(option.Name) {
			t.Errorf("%s has a character a path cannot carry plainly; '#' would end the path at it", option.Name)
		}

		if len(SysConfigPrefix+option.Name) > 64 {
			t.Errorf("%s does not fit the settings table's key of 64 characters", option.Name)
		}

		var sent any = option.Default

		switch option.Type {
		case ConfigBool:
			sent = option.Default == "true"
		case ConfigNumber:
			number, _ := strconv.ParseFloat(option.Default, 64)
			sent = number
		case ConfigAddresses:
			addresses := map[string]any{}
			if err := json.Unmarshal([]byte(option.Default), &addresses); err != nil {
				t.Errorf("%s has no addresses for its default: %v", option.Name, err)
			}

			sent = addresses
		}

		if canonical, ok := option.Canonical(sent); !ok || canonical != option.Default {
			t.Errorf("%s cannot hold its own default %q", option.Name, option.Default)
		}

		if offers := len(option.Choices); (option.Type == ConfigChoice) != (offers > 1) {
			t.Errorf("%s is a %s offering %d values", option.Name, option.Type, offers)
		}

		if (option.Type == ConfigNumber) != (option.Least < option.Most) {
			t.Errorf("%s is a %s from %d to %d", option.Name, option.Type, option.Least, option.Most)
		}

		if option.Group == "" || option.Description == "" {
			t.Errorf("%s has no group or no description", option.Name)
		}

		if option.Access != ConfigExternal && option.Access != ConfigInternal {
			t.Errorf("%s has the access %q", option.Name, option.Access)
		}
	}
}

// A value is checked against the option it is sent for: text by its length and
// its lines, a switch by being true or false, a choice by being one of those
// offered, a number by being whole and within its bounds.
func TestAConfigValueIsCheckedAgainstItsOption(t *testing.T) {
	hook, _ := ConfigOptionNamed(ConfigTicketHook)
	divider, _ := ConfigOptionNamed(ConfigTicketHookDivider)
	unlock := ConfigOption{Name: "Test::Switch", Type: ConfigBool, Default: "true"}
	paper := ConfigOption{Name: "Test::Choice", Type: ConfigChoice, Default: "A4", Choices: []string{"A4", "A5"}}
	pages := ConfigOption{Name: "Test::Number", Type: ConfigNumber, Default: "100", Least: 1, Most: 1000}

	for _, tc := range []struct {
		name   string
		option ConfigOption
		value  any
		want   string
		ok     bool
	}{
		{"text", hook, "Call#", "Call#", true},
		{"text at the limit", hook, "abcdefghijklmnopqrst", "abcdefghijklmnopqrst", true},
		{"text over the limit", hook, "abcdefghijklmnopqrstu", "", false},
		{"text across lines", hook, "Call\n#", "", false},
		{"not text", hook, 5.0, "", false},
		{"a space is kept", divider, ": ", ": ", true},
		{"spaces count", divider, "      ", "", false},
		{"a switch", unlock, false, "false", true},
		{"a switch spelled as text", unlock, "false", "", false},
		{"a value offered", paper, "A5", "A5", true},
		{"a value not offered", paper, "B5", "", false},
		{"a value offered in small letters", paper, "a5", "", false},
		{"no value of those offered", paper, "", "", false},
		{"the place of a value", paper, 1.0, "", false},
		{"a number", pages, 25.0, "25", true},
		{"the least", pages, 1.0, "1", true},
		{"less than the least", pages, 0.0, "", false},
		{"the most", pages, 1000.0, "1000", true},
		{"more than the most", pages, 1001.0, "", false},
		{"a number that is not whole", pages, 2.5, "", false},
		{"a number spelled as text", pages, "25", "", false},
		{"no number", pages, nil, "", false},
	} {
		got, ok := tc.option.Canonical(tc.value)
		if got != tc.want || ok != tc.ok {
			t.Errorf("%s: %q, %t; want %q, %t", tc.name, got, ok, tc.want, tc.ok)
		}
	}

	if typed := unlock.Typed("false"); typed != false {
		t.Errorf("a switch stored as false reads as %v", typed)
	}

	if typed := pages.Typed("25"); typed != 25 {
		t.Errorf("a number stored as 25 is handed out as %#v", typed)
	}

	if typed := paper.Typed("A5"); typed != "A5" {
		t.Errorf("a choice stored as A5 is handed out as %#v", typed)
	}
}

// An option of addresses keeps one for each language it is sent one in, whatever order they
// come in, and hands them out by their language. One left empty is none, so that emptying a
// field takes its address away. A language the interface does not speak is refused, and so
// is anything a link may not lead to.
func TestAnOptionOfAddressesKeepsOneForEachLanguage(t *testing.T) {
	option := ConfigOption{Name: "Test::Manual", Type: ConfigAddresses, Default: "{}", MaxLength: 30}
	longest := "https://help.example/" + strings.Repeat("a", 9)

	for _, tc := range []struct {
		name string
		sent any
		want string
		ok   bool
	}{
		{"one in each language", map[string]any{"en": "https://help.example/en", "de": "http://help.example/de"},
			`{"de":"http://help.example/de","en":"https://help.example/en"}`, true},
		{"spaces around it", map[string]any{"en": " https://help.example "}, `{"en":"https://help.example"}`, true},
		{"one left empty", map[string]any{"en": "", "de": "https://help.example"}, `{"de":"https://help.example"}`, true},
		{"none", map[string]any{}, "{}", true},
		{"one at the limit", map[string]any{"en": longest}, `{"en":"` + longest + `"}`, true},
		{"one over the limit", map[string]any{"en": longest + "a"}, "", false},
		{"a language nobody reads here", map[string]any{"xx": "https://help.example"}, "", false},
		{"a script", map[string]any{"en": "javascript:alert(1)"}, "", false},
		{"no scheme", map[string]any{"en": "help.example"}, "", false},
		{"no host", map[string]any{"en": "https:///manual"}, "", false},
		{"no text", map[string]any{"en": 5.0}, "", false},
		{"one for no language", "https://help.example", "", false},
		{"nothing", nil, "", false},
	} {
		if got, ok := option.Canonical(tc.sent); got != tc.want || ok != tc.ok {
			t.Errorf("%s: %q, %t; want %q, %t", tc.name, got, ok, tc.want, tc.ok)
		}
	}

	for stored, want := range map[string]map[string]string{
		`{"de":"http://help.example/de"}`: {"de": "http://help.example/de"}, "{}": {},
	} {
		if got, ok := option.Typed(stored).(map[string]string); !ok || got == nil || !maps.Equal(got, want) {
			t.Errorf("%s is handed out as %#v, want %#v", stored, option.Typed(stored), want)
		}
	}

	if got := option.Typed("no addresses"); got != nil {
		t.Errorf("what is no object of addresses is handed out as %#v, want null", got)
	}
}

// A calendar option keeps a calendar by its id - sent as a number or as text,
// whole and above nought - or nothing at all for none, and hands it out as the
// id or as null.
func TestACalendarOptionKeepsAnIDOrNothing(t *testing.T) {
	option := ConfigOption{Name: "TimeWorkingHours", Type: ConfigCalendar}

	for sent, want := range map[any]string{nil: "", "": "", float64(7): "7", "12": "12"} {
		if got, ok := option.Canonical(sent); !ok || got != want {
			t.Errorf("%#v was kept as %q, %t; want %q", sent, got, ok, want)
		}
	}

	for _, refused := range []any{float64(0), float64(-3), 2.5, "0", "seven", true} {
		if got, ok := option.Canonical(refused); ok {
			t.Errorf("%#v was taken as %q", refused, got)
		}
	}

	if got := option.Typed("7"); got != uint(7) {
		t.Errorf("a stored 7 is handed out as %#v", got)
	}

	if got := option.Typed(""); got != nil {
		t.Errorf("no calendar is handed out as %#v, want null", got)
	}
}
