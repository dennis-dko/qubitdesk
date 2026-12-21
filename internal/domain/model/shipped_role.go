package model

import "slices"

// The roles an installation ships, named as the help desk QubitDesk follows
// names them: in every language, as names are, while what each is for is
// translated where it is shown. They are additive - an account holds several,
// and what they grant adds up - which is why so many of them grant one thing.
//
// Two of them go beyond that help desk's own set, Change Reader and Change
// Manager, because change management is QubitDesk's and none of its roles reads
// it. The Service Desk's ticket role is named after the team it works in here.
const (
	RoleSuperuser              = "Superuser"
	RoleSystemAdmin            = "System Admin"
	RoleAgentUser              = "Agent User"
	RoleTicketReader           = "Ticket Reader"
	RoleTicketAgent            = "Ticket Agent"
	RoleWebformTicketCreator   = "Webform Ticket Creator"
	RoleFAQReader              = "FAQ Reader"
	RoleFAQEditor              = "FAQ Editor"
	RoleFAQAdmin               = "FAQ Admin"
	RoleAssetReader            = "Asset Reader"
	RoleAssetMaintainer        = "Asset Maintainer"
	RoleAssetReaderBase        = "Asset Reader Base Permission"
	RoleAssetMaintainerBase    = "Asset Maintainer Base Permission"
	RoleCustomerReader         = "Customer Reader"
	RoleCustomerManager        = "Customer Manager"
	RoleCustomer               = "Customer"
	RoleReportUser             = "Report User"
	RoleReportManager          = "Report Manager"
	RoleTicketAgentServiceDesk = "Ticket Agent (Service Desk)"
	RoleTicketAgentBase        = "Ticket Agent Base Permission"
	RoleTextModuleAdmin        = "Textmodule Admin"
	RoleChangeReader           = "Change Reader"
	RoleChangeManager          = "Change Manager"
)

// FixedRoles are the shipped roles nothing changes or deletes, because they
// answer questions asked elsewhere: Superuser is the built-in administrator's
// and the way back into an installation's settings, System Admin is what sets
// an installation up, Agent User is what makes an account one of the staff, and
// Customer is what the portal hands a contact. Every other shipped role is the
// installation's to change or delete.
func FixedRoles() []string {
	return []string{RoleSuperuser, RoleSystemAdmin, RoleAgentUser, RoleCustomer}
}

// NewAccountRoles are the roles an account is given where nobody says
// otherwise, the main one first: the agent's day as the help desk QubitDesk
// follows gives it - every ticket, the knowledge base, the assets, the
// customers, the reports and the changes to read.
func NewAccountRoles() []string {
	return []string{
		RoleTicketAgent, RoleAgentUser, RoleFAQReader, RoleAssetReader, RoleCustomerReader, RoleReportUser,
		RoleChangeReader,
	}
}

// ServiceDeskTeams are the teams the Service Desk's ticket role works in.
func ServiceDeskTeams() []string {
	return []string{"Service Desk", "Monitoring"}
}

// DefaultRoles is every role an installation ships, as it ships it.
func DefaultRoles() []Role {
	ticketWork := []string{PermTicketRead, PermTicketCreate, PermTicketWrite, PermCustomerRead, PermReportRead}

	return []Role{
		{Name: RoleSuperuser, IsSystem: true, AllTeams: AccessWrite, AllClasses: AccessWrite,
			Description: "Administers the installation: every right on everything, in every team and every asset class",
			Permissions: AdminPermissions()},
		{Name: RoleSystemAdmin, AllClasses: AccessWrite,
			Description: "Sets the installation up - the accounts, the roles, the settings, the teams, the automation, " +
				"the communication, the catalog, the contacts and the assets - and works no tickets; held with Agent User",
			Permissions: []string{
				PermUserRead, PermUserWrite, PermUserDelete, PermRoleRead, PermRoleWrite, PermSettingsManage,
				PermQueueWrite, PermAutomationWrite, PermCommunicationWrite, PermTextModuleWrite, PermCatalogWrite,
				PermFAQCategoryWrite, PermCustomerRead, PermCustomerWrite, PermAssetRead, PermAssetWrite,
			}},
		{Name: RoleAgentUser,
			Description: "Signs in to the staff side and grants nothing else; the roles held beside it give the rights"},
		{Name: RoleTicketReader, AllTeams: AccessRead,
			Description: "Reads every ticket in every team",
			Permissions: []string{PermTicketRead, PermCustomerRead, PermReportRead}},
		{Name: RoleTicketAgent, AllTeams: AccessWrite,
			Description: "Opens and works on every ticket in every team",
			Permissions: ticketWork},
		{Name: RoleWebformTicketCreator,
			Description: "Opens tickets through a web form",
			Permissions: []string{PermTicketCreate}},
		{Name: RoleFAQReader,
			Description: "Reads every FAQ article",
			Permissions: []string{PermFAQRead}},
		{Name: RoleFAQEditor,
			Description: "Writes and changes the FAQ articles",
			Permissions: []string{PermFAQRead, PermFAQWrite}},
		{Name: RoleFAQAdmin,
			Description: "Keeps the FAQ categories",
			Permissions: []string{PermFAQRead, PermFAQCategoryWrite}},
		{Name: RoleAssetReader, AllClasses: AccessRead,
			Description: "Reads the assets of every class",
			Permissions: []string{PermAssetRead}},
		{Name: RoleAssetMaintainer, AllClasses: AccessWrite,
			Description: "Makes and maintains the assets of every class",
			Permissions: []string{PermAssetRead, PermAssetWrite}},
		{Name: RoleAssetReaderBase,
			Description: "Reads assets, of the classes another role gives it",
			Permissions: []string{PermAssetRead}},
		{Name: RoleAssetMaintainerBase,
			Description: "Makes and maintains assets, of the classes another role gives it",
			Permissions: []string{PermAssetRead, PermAssetWrite}},
		{Name: RoleCustomerReader,
			Description: "Reads every organisation and contact",
			Permissions: []string{PermCustomerRead}},
		{Name: RoleCustomerManager,
			Description: "Makes and changes the organisations and the contacts",
			Permissions: []string{PermCustomerRead, PermCustomerWrite}},
		{Name: RoleCustomer, UsageContext: UsageCustomer,
			Description: "A customer: signs in to the portal and follows their own tickets",
			Permissions: CustomerPermissions()},
		{Name: RoleReportUser,
			Description: "Reads the reports",
			Permissions: []string{PermReportRead}},
		{Name: RoleReportManager,
			Description: "Keeps the reports",
			Permissions: []string{PermReportRead}},
		{Name: RoleTicketAgentServiceDesk,
			Description: "Works in the Service Desk and its Monitoring, with the rights Ticket Agent Base Permission gives"},
		{Name: RoleTicketAgentBase,
			Description: "Opens and works on tickets, in the teams another role gives it",
			Permissions: ticketWork},
		{Name: RoleTextModuleAdmin,
			Description: "Keeps the text modules",
			Permissions: []string{PermTextModuleWrite}},
		{Name: RoleChangeReader,
			Description: "Reads the changes and their work orders",
			Permissions: []string{PermChangeRead}},
		{Name: RoleChangeManager,
			Description: "Plans and changes the changes and their work orders",
			Permissions: []string{PermChangeRead, PermChangeWrite}},
	}
}

// AgentPermissions are what an account given the new-account roles may do
// together - an agent's own work, which a role reaching beyond goes past.
func AgentPermissions() []string {
	var rights []string

	for _, role := range DefaultRoles() {
		if !slices.Contains(NewAccountRoles(), role.Name) {
			continue
		}

		for _, right := range role.Permissions {
			if !slices.Contains(rights, right) {
				rights = append(rights, right)
			}
		}
	}

	return rights
}

// ShippedDescription is the description a role QubitDesk ships carries as it
// ships, and false for a name no shipped role has.
func ShippedDescription(name string) (string, bool) {
	for _, role := range DefaultRoles() {
		if role.Name == name {
			return role.Description, true
		}
	}

	return "", false
}
