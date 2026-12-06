package scene

// Menu is what can be done with the song or episode a menu belongs to. A
// style fills the native menu with its items, in their order.
type Menu struct {
	Items []MenuItem
}

// MenuItem is one line of a menu: a thing to do, a rule between groups, or a
// submenu of its own.
type MenuItem struct {
	Label string
	// Separator draws a rule instead of a line.
	Separator bool
	// Disabled says the item cannot be chosen now, and Checked that it is
	// one of the states a group of items offers.
	Disabled bool
	Checked  bool
	// Dangerous marks an item that throws something away.
	Dangerous bool
	// Action is what choosing the item asks for.
	Action Action
	// Submenu holds the items of a menu under this one, which Label names.
	Submenu []MenuItem
}
