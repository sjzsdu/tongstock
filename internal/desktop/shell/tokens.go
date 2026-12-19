// Package shell builds the single-window shell of the TongStock desktop app:
// a top bar, a self-built sidebar and a router that shows the pages in the
// content area.
//
// The shell owns the window's chrome only. The pages themselves are mounted
// by the issues that migrate them, through Shell.Register.
package shell

import (
	"time"

	"github.com/egoist/mygo/style"
)

// The shell's measurements (desktop-shell spec §1-§2).
const (
	// SidebarWidth is the width of the sidebar when it shows its labels.
	SidebarWidth = 224
	// SidebarCollapsedWidth is the width of the sidebar when it shows only
	// its icons.
	SidebarCollapsedWidth = 56
	// TopBarHeight is the height of the top bar.
	TopBarHeight = 48
	// NavItemHeight is the height of one sidebar item.
	NavItemHeight = 32
	// ContentMaxWidth is the widest the page content grows; it stays
	// centered, with the room around it left empty.
	ContentMaxWidth = 1120
	// NarrowWidth is the content width below which the sidebar collapses
	// into an icon column.
	NarrowWidth = 1100
	// CollapseDuration is how long the sidebar takes to collapse or open.
	CollapseDuration = 200 * time.Millisecond
)

// Spacing ladder of the shell (desktop-shell spec §4).
const (
	Space4  = 4
	Space8  = 8
	Space12 = 12
	Space16 = 16
	Space20 = 20
	Space24 = 24
)

// Radius ladder of the shell (desktop-shell spec §4).
const (
	Radius6  = 6
	Radius8  = 8
	Radius10 = 10
	Radius12 = 12
)

// Font sizes of the shell (desktop-shell spec §4).
const (
	FontSizeDisplay = 20
	FontSizeSection = 15
	FontSizeBody    = 13
	FontSizeMuted   = 12
)

// The shell's colors (desktop-shell spec §4). The desktop app is a dark
// single theme, so these do not follow the system's appearance.
var (
	colorPageBg    = style.Hex("#0b1220")
	colorSurface   = style.Hex("#111827")
	colorSidebarBg = style.Hex("#0f172a")
	colorBorder    = style.Hex("#1f2937")
	colorPrimary   = style.Hex("#1677ff")
	colorText      = style.Hex("#e2e8f0")
	colorTextMuted = style.Hex("#94a3b8")

	// The status colors of ADR-0001, shared by the freshness badge, the
	// health signals and the action badges.
	colorStatusOK        = style.Hex("#22c55e")
	colorStatusAttention = style.Hex("#f59e0b")
	colorStatusBlocked   = style.Hex("#ef4444")
	colorNeutral         = style.Hex("#94a3b8")
)

// The type scale of the shell (desktop-shell spec §4).
const (
	fontSizeTitle   = 15
	fontSizeBody    = 13
	fontSizeMuted   = 12
	fontSizeGroup   = 11
	fontSizeHeading = 20
)
