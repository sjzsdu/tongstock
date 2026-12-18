package shell

import "github.com/egoist/mygo/ui"

// The icons of the sidebar, drawn as strokes so that they stay clear at
// 16-18 DIPs. MyGo paints an icon in the color of the text, so the shapes
// only need to be there.
const iconStroke = ` fill="none" stroke="#ffffff" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"`

// mustIcon parses an icon, panicking when it cannot: the icons are
// constants of this package, so a broken one is a bug here, not a runtime
// condition to handle.
func mustIcon(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"` + iconStroke + `>` + body + `</svg>`))
}

var (
	// iconToday is a calendar: the day's decisions.
	iconToday = mustIcon(`<rect x="3" y="5" width="18" height="16" rx="2"/><path d="M8 3v4M16 3v4M3 10h18"/>`)
	// iconPositions is a case of holdings.
	iconPositions = mustIcon(`<rect x="3" y="7" width="18" height="13" rx="2"/><path d="M8 7V5a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2M3 12h18"/>`)
	// iconMethods is a set of sliders: the methods tuned.
	iconMethods = mustIcon(`<path d="M4 7h8M17 7h3M4 17h3M12 17h8"/><circle cx="14.5" cy="7" r="2.2"/><circle cx="9.5" cy="17" r="2.2"/>`)
	// iconParadigms are layers stacked on each other.
	iconParadigms = mustIcon(`<path d="M12 3l9 5-9 5-9-5 9-5z"/><path d="M3 12.5l9 5 9-5"/>`)
	// iconSelection is a funnel: the signals filtered.
	iconSelection = mustIcon(`<path d="M3 5h18l-7 8.2V19l-4 2v-7.8L3 5z"/>`)
	// iconWatchlist is a star.
	iconWatchlist = mustIcon(`<path d="M12 3.5l2.7 5.5 6 .9-4.35 4.25 1.03 6L12 17.4l-5.38 2.85 1.03-6L3.3 9.9l6-.9L12 3.5z"/>`)
	// iconPools is a grid of tiles.
	iconPools = mustIcon(`<rect x="3" y="3" width="7.5" height="7.5" rx="1.6"/><rect x="13.5" y="3" width="7.5" height="7.5" rx="1.6"/><rect x="3" y="13.5" width="7.5" height="7.5" rx="1.6"/><rect x="13.5" y="13.5" width="7.5" height="7.5" rx="1.6"/>`)
	// iconChart is a candlestick chart.
	iconChart = mustIcon(`<rect x="5" y="9" width="4" height="8" rx="1"/><path d="M7 4v5M7 17v3"/><rect x="15" y="6" width="4" height="11" rx="1"/><path d="M17 3v3M17 17v4"/>`)
	// iconSettings is a gear.
	iconSettings = mustIcon(`<circle cx="12" cy="12" r="3"/><path d="M12 2.5v3M12 18.5v3M2.5 12h3M18.5 12h3M5.2 5.2l2.1 2.1M16.7 16.7l2.1 2.1M18.8 5.2l-2.1 2.1M7.3 16.7l-2.1 2.1"/>`)
	// iconBrand is the mark of the app in the sidebar's brand row.
	iconBrand = mustIcon(`<path d="M5 15.5V9M10 15.5V5M15 15.5v-4M20 15.5V7"/><path d="M3.5 19h17"/>`)
	// iconSearch is the magnifier of the search box.
	iconSearch = mustIcon(`<circle cx="11" cy="11" r="6.5"/><path d="M16 16l4.5 4.5"/>`)
)
