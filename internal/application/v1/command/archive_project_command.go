package command

// ArchiveProjectCommand puts a completed project into the archive.
type ArchiveProjectCommand struct {
	ID uint

	// ActorID is whose project it has to be: the owner's, or the account a
	// manager acts for. Zero is enforcement switched off.
	ActorID uint
}
