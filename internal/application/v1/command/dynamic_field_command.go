package command

// DynamicFieldCommand adds a dynamic field or changes one. Adding needs Name,
// Label, Object and Type; changing leaves a nil field as it was, and never
// changes the name, the object or the type, which what the field holds
// already was kept under.
type DynamicFieldCommand struct {
	Name      *string
	Label     *string
	Object    *string
	Type      *string
	Options   *[]FieldOptionCommand
	MaxLength *int
	Customer  *bool
	Valid     *bool
	Position  *int
}

// FieldOptionCommand is one value a selection offers.
type FieldOptionCommand struct {
	Key   string
	Label string
}
