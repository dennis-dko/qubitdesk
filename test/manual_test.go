package test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/selfupdate"
)

// The manuals the help leads to as shipped are documents of this repository, at its address
// on GitHub, so a document renamed or moved would leave the help of every installation
// leading to a page that is not there - and nothing else in the tree would say so.
func TestTheManualsThatShipAreInTheRepository(t *testing.T) {
	home := strings.TrimSuffix(selfupdate.Releases, "releases") + "blob/main/"
	found := 0

	for _, option := range model.ConfigOptions() {
		if option.Type != model.ConfigAddresses {
			continue
		}

		var addresses map[string]string
		if err := json.Unmarshal([]byte(option.Default), &addresses); err != nil {
			t.Fatalf("%s ships with no object of addresses: %v", option.Name, err)
		}

		for language, address := range addresses {
			document, ours := strings.CutPrefix(address, home)
			if !ours {
				t.Errorf("%s leads to %s in %q, which is not a document at %s", option.Name, address, language, home)

				continue
			}

			if _, err := os.Stat(filepath.Join("..", filepath.FromSlash(document))); err != nil {
				t.Errorf("%s leads to %s in %q, and the repository has no such document: %v", option.Name, document, language, err)
			}

			found++
		}
	}

	if found == 0 {
		t.Fatal("no manual ships with an address; this test is reading nothing")
	}
}
