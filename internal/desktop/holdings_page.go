package desktop

import (
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// HoldingsService is what the holdings and trading page reads. *Facade
// implements it; the page is a stub until the next batch fills it in.
type HoldingsService interface{}

// MountHoldingsPages mounts the holdings and trading routes of the shell.
func MountHoldingsPages(sh *shell.Shell, svc any) {
	sh.Register(shell.RouteHoldings, HoldingsPage(svc))
}

// HoldingsPage is the holdings and trading page: a stub for now, replaced by
// the next batch.
func HoldingsPage(svc any) shell.Page {
	return func(code string) {
		ui.Column().Style(shellPageStyle).Children(func() {
			ui.Text("持仓与交易").Style(shellSectionTitle)
			ui.Column().Style(shellCardStyle).Children(func() {
				ui.Text("建设中").Style(shellBodyText)
				ui.Text("持仓与交易正在建设中，后续版本提供完整的交易流程。").Style(shellMutedText)
				if code != "" {
					ui.Text(code).Style(shellMutedText)
				}
			})
		})
	}
}
