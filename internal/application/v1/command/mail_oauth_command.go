package command

import "github.com/dennis-dko/qubitdesk/internal/domain/model"

// MailOAuthProfileCommand creates a sign-in profile for a mail provider or
// changes one. Creating needs Name, AuthURL, TokenURL and ClientID; changing
// leaves a nil field as it was. ClientSecret is a secret: given empty it is
// taken away, and it is never read back.
type MailOAuthProfileCommand struct {
	Name         *string
	AuthURL      *string
	TokenURL     *string
	ClientID     *string
	ClientSecret *string
	Scope        *string
	PKCE         *bool
	Valid        *bool
	// Validity sets the validity in all three states and wins over Valid,
	// which knows two.
	Validity *model.Validity
}
