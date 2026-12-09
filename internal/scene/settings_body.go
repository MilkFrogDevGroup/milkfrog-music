package scene

// SettingsBody is one section of the settings: the groups of rows a skin
// draws, in the order the app put them. Mobile says the rows are a phone's.
type SettingsBody struct {
	Mobile bool
	Groups []SettingsBodyGroup
}

// SettingsBodyGroup is a run of settings under one name: a card in the
// window, rounded rows on a phone. An empty title leaves the name out.
type SettingsBodyGroup struct {
	Title string
	Rows  []SettingsBodyRow
}

// SettingsBodyRow is one setting, or a block the group holds whole.
type SettingsBodyRow struct {
	Label, Desc string
	// Short keeps the description to one line, for a value as long as a path.
	Short bool
	// Block draws Control without the label and description beside it: a
	// picker or a list that lays itself out.
	Block   bool
	Control SettingsControl
}

// SettingsControlKind is what a row's control is.
type SettingsControlKind uint8

const (
	SettingsControlNone SettingsControlKind = iota
	// SettingsControlSwitch is a switch, its state in On.
	SettingsControlSwitch
	// SettingsControlSelect is a menu of Options, Choice chosen.
	SettingsControlSelect
	// SettingsControlSegmented is a row of equal segments, Choice chosen.
	SettingsControlSegmented
	// SettingsControlButton is a button carrying Text.
	SettingsControlButton
	// SettingsControlText is a line of words, in Text.
	SettingsControlText
	// SettingsControlSkinPicker offers every registered skin as a card.
	SettingsControlSkinPicker
	// SettingsControlList is a list of rows that may be reordered.
	SettingsControlList
	// SettingsControlAccount is who is signed in, with the way out.
	SettingsControlAccount
	// SettingsControlCluster lays its Children out in a row.
	SettingsControlCluster
)

// SettingsControl is the control at the end of a settings row. Action is
// what a change or a press asks for; a switch, select or segment fills in
// Value when it sends it.
type SettingsControl struct {
	Kind     SettingsControlKind
	Key      string
	On       bool
	Disabled bool
	// Text is a button's words or a line of text; a list's hint.
	Text string
	// Label names what a list's rows are, for their labels.
	Label string
	// Primary draws a button as the row's main action.
	Primary bool
	Options []string
	Choice  int
	// Width is a select's width, zero for the control's own.
	Width  float32
	Action Action
	// Skin is the skin chosen now, for SettingsControlSkinPicker.
	Skin string
	// Items are the rows of SettingsControlList.
	Items []SettingsListItem
	// Account is who is signed in, for SettingsControlAccount.
	Account *SettingsAccount
	// Children are the parts of SettingsControlCluster.
	Children []SettingsControl
}

// SettingsListItem is one row of an ordered list of settings: a lyric source
// and whether it is on. Its toggle and moves carry what pressing them asks
// for; a nil move leaves that button out.
type SettingsListItem struct {
	Key      string
	Label    string
	Sub      string
	On       bool
	Disabled bool
	Toggle   Action
	// ToggleDisabled keeps the switch from changing, for the last source on.
	ToggleDisabled bool
	// Open adds a chevron at the end that opens what the row is about.
	Open     Action
	Up, Down Action
	// Drag says the row may be dragged to another place.
	Drag bool
}

// SettingsAccount is the listener signed in, with their way out.
type SettingsAccount struct {
	Name   string
	Sub    string
	Avatar string
	Logout Action
}
