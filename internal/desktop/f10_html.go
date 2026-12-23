package desktop

import (
	"github.com/sjzsdu/tongstock/internal/desktop/f10html"
)

// The F10 column as a rich document.
//
// The document is what the reader sees on the beautified face of a column:
// the numbers of the column, drawn so that they can be read at a glance.
// Nothing is computed here — the document takes the cells of the column as
// they are, and the plan of the model as it was checked.

// F10HTMLDocument turns one F10 column and the plan of the model into the
// document the page shows.
//
// The plan is optional: without it the document shows the column alone,
// laid out for reading, and says that there is no AI view of it yet.
func F10HTMLDocument(code, name, block string, content CompanyContentView, plan F10BeautifyView, hasPlan bool) f10html.Document {
	doc := f10html.Document{
		Code:    code,
		Name:    name,
		Block:   block,
		HasPlan: hasPlan,
	}
	for _, section := range content.Sections {
		doc.Sections = append(doc.Sections, f10html.Section{
			Kind:   f10HTMLKind(section.Kind),
			Title:  section.Title,
			Header: section.Header,
			Pairs:  section.Pairs,
			Rows:   section.Rows,
			Text:   section.Text,
		})
	}
	doc.Plan = f10html.Plan{
		Summary:  plan.Summary,
		Warnings: plan.Warnings,
	}
	for _, highlight := range plan.Highlights {
		doc.Plan.Highlights = append(doc.Plan.Highlights, f10html.Highlight{
			Section: highlight.Section,
			Title:   highlight.Title,
			Label:   highlight.Label,
			Values:  highlight.Values,
		})
	}
	for _, metric := range plan.Metrics {
		doc.Plan.Metrics = append(doc.Plan.Metrics, f10html.Metric{
			Label: metric.Label,
			Value: metric.Value,
		})
	}
	for _, chart := range plan.Charts {
		doc.Plan.Charts = append(doc.Plan.Charts, f10html.Chart{
			Title:      chart.Title,
			Kind:       chart.Kind,
			Categories: chart.Categories,
			Values:     chart.Values,
			Labels:     chart.Labels,
		})
	}
	return doc
}

// f10HTMLKind is the kind of a section of the column, as the document
// reads it.
func f10HTMLKind(kind CompanySectionKind) f10html.Kind {
	switch kind {
	case CompanySectionHeader:
		return f10html.Header
	case CompanySectionTable:
		return f10html.Table
	default:
		return f10html.Text
	}
}
