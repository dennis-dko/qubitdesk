package command

// OrganisationCommand creates an organisation or changes one. Creating needs
// Name; changing leaves a nil field as it was. The number, the address, the
// website and the note are emptied by sending them empty, since an empty value is
// a value they can hold, and the domains by sending none.
type OrganisationCommand struct {
	Name    *string
	Number  *string
	Address *string
	URL     *string
	Note    *string
	Domains *[]string
	Valid   *bool

	// Fields sets the dynamic fields it names, by name: the values each is to
	// hold, none to clear it. A field it does not name is left as it is.
	Fields map[string][]string
}

// ContactCommand creates a contact or changes one. Creating needs Name; changing
// leaves a nil field as it was. The organisation is the one field that has to be
// emptiable and cannot say so by being empty, so ClearOrganisation says it.
type ContactCommand struct {
	Name              *string
	Email             *string
	Phone             *string
	Note              *string
	OrganisationID    *uint
	ClearOrganisation bool
	Valid             *bool
	SeesOrganisation  *bool

	// Fields sets the dynamic fields it names, as an organisation's does.
	Fields map[string][]string
}
