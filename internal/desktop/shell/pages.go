package shell

import "github.com/egoist/mygo/style"

// The tokens the pages of the shell use (desktop-shell spec §4). They are
// the shell's own, so that a page and the chrome around it look alike.
var (
	// Surface is the color of a card.
	Surface = colorSurface
	// Border is the color of the line around a card.
	Border = colorBorder
	// Text is the color of the text of a page.
	Text = colorText
	// TextMuted is the color of the secondary text of a page.
	TextMuted = colorTextMuted
	// Primary is the color of what a page acts on.
	Primary = colorPrimary
	// StatusOK, StatusAttention and StatusBlocked are the three states of
	// the data (ADR-0001).
	StatusOK        = colorStatusOK
	StatusAttention = colorStatusAttention
	StatusBlocked   = colorStatusBlocked
)

// The quote colors of the pages (desktop-shell spec §4): 涨红跌绿, the rule
// of ADR-0001. A price that did not move keeps the neutral color.
var (
	PriceUp   = style.Hex("#ef4444")
	PriceDown = style.Hex("#22c55e")
	PriceFlat = style.Hex("#cbd5e1")
)

// The type scale of the pages (desktop-shell spec §4).
const (
	// FontSection is the size of the title of a section of a page.
	FontSection = fontSizeTitle
	// FontBody is the size of the text of a page.
	FontBody = fontSizeBody
	// FontMuted is the size of the secondary text of a page.
	FontMuted = fontSizeMuted
	// FontLabel is the size of the label of a field.
	FontLabel = fontSizeGroup
)

// StockPath returns the route of the detail page of the stock with the
// code: it is where the search box of the sidebar and the rows of the
// list pages go.
func StockPath(code string) string { return stockPath(code) }

// ChartPath returns the route of the K-line page of the stock with the
// code.
func ChartPath(code string) string { return chartPath(code) }

// IndexPath returns the route of the detail page of the market index with
// the code.
func IndexPath(code string) string { return indexPath(code) }

// SetSearchError shows the message beside the search box of the sidebar,
// in place of a dialog: what the search cannot find is said where it was
// typed.
func (s *Shell) SetSearchError(message string) { s.searchError.Set(message) }
