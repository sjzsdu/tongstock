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
	// iconHome is a house: the home page that opens the app.
	iconHome = mustIcon(`<path d="M3 11l9-7 9 7"/><path d="M5 10v10h14V10"/><path d="M10 20v-6h4v6"/>`)
	// iconToday is a calendar: the day's decisions.
	iconToday = mustIcon(`<rect x="3" y="5" width="18" height="16" rx="2"/><path d="M8 3v4M16 3v4M3 10h18"/>`)
	// iconPositions is a case of holdings.
	iconPositions = mustIcon(`<rect x="3" y="7" width="18" height="13" rx="2"/><path d="M8 7V5a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2M3 12h18"/>`)
	// iconMethods is a set of sliders: the methods tuned.
	iconMethods = mustIcon(`<path d="M4 7h8M17 7h3M4 17h3M12 17h8"/><circle cx="14.5" cy="7" r="2.2"/><circle cx="9.5" cy="17" r="2.2"/>`)
	// iconSelection is a funnel: the signals filtered.
	iconSelection = mustIcon(`<path d="M3 5h18l-7 8.2V19l-4 2v-7.8L3 5z"/>`)
	// iconReview is a notebook with a pen: the daily review record.
	iconReview = mustIcon(`<path d="M5 4h11a2 2 0 0 1 2 2v14H7a2 2 0 0 1-2-2V4z"/><path d="M9 8h6M9 12h4"/><path d="M19 14l-5 5v2h2l5-5z"/>`)
	// iconWatchlist is a star.
	iconWatchlist = mustIcon(`<path d="M12 3.5l2.7 5.5 6 .9-4.35 4.25 1.03 6L12 17.4l-5.38 2.85 1.03-6L3.3 9.9l6-.9L12 3.5z"/>`)
	// iconPools is a grid of tiles.
	iconPools = mustIcon(`<rect x="3" y="3" width="7.5" height="7.5" rx="1.6"/><rect x="13.5" y="3" width="7.5" height="7.5" rx="1.6"/><rect x="3" y="13.5" width="7.5" height="7.5" rx="1.6"/><rect x="13.5" y="13.5" width="7.5" height="7.5" rx="1.6"/>`)
	// iconChart is a candlestick chart.
	iconChart = mustIcon(`<rect x="5" y="9" width="4" height="8" rx="1"/><path d="M7 4v5M7 17v3"/><rect x="15" y="6" width="4" height="11" rx="1"/><path d="M17 3v3M17 17v4"/>`)
	// iconBlocks are boxes grouped together.
	iconBlocks = mustIcon(`<rect x="3" y="4" width="8" height="7" rx="1.4"/><rect x="13" y="4" width="8" height="7" rx="1.4"/><rect x="3" y="13" width="8" height="7" rx="1.4"/><rect x="13" y="13" width="8" height="7" rx="1.4"/>`)
	// iconUniverse is a list of securities.
	iconUniverse = mustIcon(`<path d="M8 6h13M8 12h13M8 18h13"/><circle cx="4" cy="6" r="1"/><circle cx="4" cy="12" r="1"/><circle cx="4" cy="18" r="1"/>`)
	// iconTopics is a newspaper.
	iconTopics = mustIcon(`<path d="M4 5h13v14H5a1 1 0 0 1-1-1V5z"/><path d="M17 9h3v9a1 1 0 0 1-1 1h-2"/><path d="M7 8h7M7 12h7M7 16h4"/>`)
	// iconOps is a shield with a check.
	iconOps = mustIcon(`<path d="M12 3l8 3v6c0 5-3.4 8-8 9-4.6-1-8-4-8-9V6l8-3z"/><path d="M8.5 12l2.5 2.5 4.5-4.5"/>`)
	// iconSettings is a gear.
	iconSettings = mustIcon(`<circle cx="12" cy="12" r="3"/><path d="M12 2.5v3M12 18.5v3M2.5 12h3M18.5 12h3M5.2 5.2l2.1 2.1M16.7 16.7l2.1 2.1M18.8 5.2l-2.1 2.1M7.3 16.7l-2.1 2.1"/>`)
	// iconResearch is a magnifier over a document: the AI research workbench.
	iconResearch = mustIcon(`<path d="M4 4h11v16H4z"/><path d="M7 8h5M7 12h5M7 16h3"/><circle cx="17" cy="17" r="3.5"/><path d="M19.5 19.5l2 2"/>`)
	// iconAI is a chat bubble with a spark: the AI assistant that acts
	// in the app on the user’s behalf.
	iconAI = mustIcon(`<path d="M4 5h16a1 1 0 0 1 1 1v9a1 1 0 0 1-1 1H9l-5 4V6a1 1 0 0 1 1-1z"/><path d="M12 8.5l1.2 2.4 2.4 1.1-2.4 1.1L12 15.5l-1.2-2.4-2.4-1.1 2.4-1.1z"/>`)
	// iconSim is a flask: the simulated trading account.
	iconSim = mustIcon(`<path d="M9 3h6M10 3v6l-5 8.5A2 2 0 0 0 6.7 21h10.6a2 2 0 0 0 1.7-3.5L14 9V3"/><path d="M7.5 15h9"/>`)
	// iconHoldings is a wallet of positions and trades.
	iconHoldings = mustIcon(`<rect x="3" y="6" width="18" height="13" rx="2"/><path d="M3 10h18M7 14h4"/><circle cx="17" cy="14" r="1.5"/>`)
	// iconBrand is the mark of the app in the sidebar's brand row.
	iconBrand = mustIcon(`<path d="M5 15.5V9M10 15.5V5M15 15.5v-4M20 15.5V7"/><path d="M3.5 19h17"/>`)
	// iconSearch is the magnifier of the search box.
	iconSearch = mustIcon(`<circle cx="11" cy="11" r="6.5"/><path d="M16 16l4.5 4.5"/>`)
	// iconFullscreen is the four corners of a fullscreen view.
	iconFullscreen = mustIcon(`<path d="M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5"/>`)
	// iconChevronUp folds a panel away.
	iconChevronUp = mustIcon(`<path d="M6 14l6-6 6 6"/>`)
	// iconChevronDown opens a folded panel back.
	iconChevronDown = mustIcon(`<path d="M6 10l6 6 6-6"/>`)
)

// IconFullscreen, IconChevronUp and IconChevronDown are the exported
// handles of the icons other packages need.
var (
	IconFullscreen  = iconFullscreen
	IconChevronUp   = iconChevronUp
	IconChevronDown = iconChevronDown
)
