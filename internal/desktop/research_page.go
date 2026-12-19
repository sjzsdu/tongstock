package desktop

import (
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// ResearchService is what the AI research workbench reads. *Facade implements
// it; the page is a stub until the next batch fills it in.
type ResearchService interface{}

// MountResearchPages mounts the AI research workbench routes of the shell.
func MountResearchPages(sh *shell.Shell, svc any) {
	sh.Register(shell.RouteResearch, ResearchPage(svc))
	sh.Register(shell.RouteResearchDetail, ResearchPage(svc))
}

// ResearchPage is the AI research workbench: a stub for now, replaced by the
// next batch.
func ResearchPage(svc any) shell.Page {
	return func(code string) {
		ui.Column().Style(shellPageStyle).Children(func() {
			ui.Text("AI 研究工作台").Style(shellSectionTitle)
			ui.Column().Style(shellCardStyle).Children(func() {
				ui.Text("建设中").Style(shellBodyText)
				ui.Text("AI 研究工作台正在建设中，后续版本提供完整的研究流程。").Style(shellMutedText)
				if code != "" {
					ui.Text(code).Style(shellMutedText)
				}
			})
		})
	}
}
