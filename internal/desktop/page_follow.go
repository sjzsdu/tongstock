package desktop

import (
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// dataVersion is the shell's data revision as the pages see it: how many
// times the chrome has heard that the data may have changed. It is a
// reader of its own so a page can follow the shell without holding it, and
// it stays at zero where no shell runs, so a page a test builds loads once
// and never reloads under it.
var dataVersion ui.Reader[int] = ui.NewSignal(0)

// FollowShellData points the pages at the shell's data revision. The
// window's startup calls it once, before the first page is mounted.
func FollowShellData(sh *shell.Shell) {
	if sh == nil {
		return
	}
	dataVersion = sh.DataVersion()
}

// followData reads a page's data again whenever the shell hears that the
// data changed — a sync that ended, the whole market refreshed — which is
// what the刷新 button in the header of every page used to do by hand. Only
// the rows are read again: the page itself, what it has open and what the
// user typed in it stay as they are.
func followData(reload func()) {
	if reload == nil {
		return
	}
	version := dataVersion
	if version == nil {
		return
	}
	ui.Watch(func() int { return version.Get() }, func(now, before int) {
		if now != before {
			reload()
		}
	})
}
