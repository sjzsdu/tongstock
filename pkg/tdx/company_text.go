package tdx

import "strings"

// TDX draws the tables of an F10 block with box drawing characters: the
// cell edges are U+2502 and the borders between the cells join them.
const (
	companyCellEdge = "│"
	companyBoxChars = "─│┌┐└┘├┤┬┴┼"
	companyTopEdge  = "┌"
)

// CompanySectionKind is what one piece of an F10 block is.
type CompanySectionKind int

const (
	// CompanySectionHeader is a heading of the block, written between 【】.
	CompanySectionHeader CompanySectionKind = iota
	// CompanySectionTable is a table of the block.
	CompanySectionTable
	// CompanySectionText is a line of prose.
	CompanySectionText
)

// CompanySection is one piece of an F10 block.
//
// TDX writes F10 as plain text: a table is a run of lines between box
// drawing characters, and a cell too long for its column wraps into the
// line below it. A block read as one string is unreadable — the columns
// of a table lose their alignment, and the reader has to tell where one
// cell ends and the next begins. So the block is parsed into the sections
// it is made of before anything shows it.
type CompanySection struct {
	// Kind is what the section is.
	Kind CompanySectionKind
	// Title is the heading of a header section.
	Title string
	// Header names the columns of a table. It is empty for a table of
	// label and value pairs, which TDX writes without a header row.
	Header []string
	// Pairs tells that the rows of a table are label and value pairs.
	Pairs bool
	// Rows are the rows of a table.
	Rows [][]string
	// Text is the line of a text section.
	Text string
}

// ParseCompanyText parses the text of one F10 block into the sections it
// is made of: the headings between 【】, the tables TDX draws with box
// characters, and the lines of prose between them.
//
// The tables come out in the shape TDX wrote them: a grid keeps its
// header row, a listing of labels and their values comes out as pairs,
// and a row that spans the whole width of the table comes out as a line
// of prose.
func ParseCompanyText(text string) []CompanySection {
	p := &companyParser{}
	p.read(strings.Split(strings.ReplaceAll(text, "\n", "\n"), "\n"))
	return p.sections
}

// companyParser reads the lines of a block into sections.
type companyParser struct {
	sections []CompanySection
	rows     [][]string
	prose    []string
}

func (p *companyParser) read(lines []string) {
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "":
			p.flushTable()
			p.flushProse()
		case isCompanyBorder(trimmed):
			// A border belongs to the table around it. A top border
			// opens a new table, so what was read before it is done.
			if strings.HasPrefix(trimmed, companyTopEdge) {
				p.flushTable()
			}
		case strings.HasPrefix(trimmed, companyCellEdge):
			p.flushProse()
			if cells := companyCells(trimmed); len(cells) > 0 {
				p.rows = append(p.rows, cells)
			}
		default:
			if title, ok := companyHeading(trimmed); ok {
				p.flushTable()
				p.flushProse()
				p.sections = append(p.sections, CompanySection{Kind: CompanySectionHeader, Title: title})
				continue
			}
			p.flushTable()
			// A line that opens with a marker starts an item of its
			// own: the lines before it are the paragraph above.
			if len(p.prose) > 0 && companyIsMarked(trimmed) {
				p.flushProse()
			}
			p.prose = append(p.prose, trimmed)
		}
	}
	p.flushTable()
	p.flushProse()
}

// flushProse closes the paragraph of prose that was read.
func (p *companyParser) flushProse() {
	if len(p.prose) == 0 {
		return
	}
	text := p.prose[0]
	for _, line := range p.prose[1:] {
		text = companyJoin(text, line)
	}
	p.prose = nil
	p.sections = append(p.sections, CompanySection{Kind: CompanySectionText, Text: text})
}

// flushTable closes the table that was read and turns it into sections.
//
// One table holds grids of different widths one after the other: a
// listing of labels and their values, a grid of figures, and rows that
// span the whole width of the table. Each of them is a section of its
// own, because each of them is read differently.
func (p *companyParser) flushTable() {
	if len(p.rows) == 0 {
		return
	}
	bands := companyBands(p.rows)
	p.rows = nil
	if companyIsListing(bands) {
		// A listing of labels and their values. TDX writes it two
		// columns wide, and puts a second pair on the same line when
		// the table has the room for it, so the pairs of the whole
		// listing are read as one table.
		rows := make([][]string, 0, len(bands)*2)
		for _, band := range bands {
			rows = append(rows, companyPairs(companyMergeRows(band.rows))...)
		}
		p.sections = append(p.sections, CompanySection{
			Kind:  CompanySectionTable,
			Pairs: true,
			Rows:  rows,
		})
		return
	}
	for _, band := range bands {
		rows := companyMergeRows(band.rows)
		if band.width == 1 {
			// A row that spans the whole width is a line of prose.
			for _, row := range rows {
				text := ""
				for _, cell := range row {
					text = companyJoin(text, cell)
				}
				if strings.TrimSpace(text) != "" {
					p.sections = append(p.sections, CompanySection{Kind: CompanySectionText, Text: text})
				}
			}
			continue
		}
		// A grid of figures: its first row names the columns.
		header := []string(nil)
		if len(rows) > 1 {
			header, rows = rows[0], rows[1:]
		}
		p.sections = append(p.sections, CompanySection{
			Kind:   CompanySectionTable,
			Header: header,
			Rows:   rows,
		})
	}
}

// companyBand is a run of rows of the same width inside one table.
type companyBand struct {
	width int
	rows  [][]string
}

// companyBands splits the rows of a table into the runs of rows that
// have the same width.
func companyBands(rows [][]string) []companyBand {
	bands := make([]companyBand, 0, 4)
	for _, row := range rows {
		width := len(row)
		if len(bands) == 0 || bands[len(bands)-1].width != width {
			bands = append(bands, companyBand{width: width})
		}
		bands[len(bands)-1].rows = append(bands[len(bands)-1].rows, row)
	}
	return bands
}

// companyIsListing tells that a table is a listing of labels and their
// values: TDX writes those two columns wide, and puts a second pair on
// the same line when the table is wide enough for it.
//
// A table of four columns on its own is a grid of figures, not a
// listing, so a listing needs a two column band to be one.
func companyIsListing(bands []companyBand) bool {
	if len(bands) == 0 {
		return false
	}
	var two bool
	for _, band := range bands {
		switch band.width {
		case 2:
			two = true
		case 4:
		default:
			return false
		}
	}
	return two
}

// companyPairs turns the rows of a listing into label and value pairs.
// A row of four cells holds two pairs.
func companyPairs(rows [][]string) [][]string {
	out := make([][]string, 0, len(rows))
	for _, row := range rows {
		switch len(row) {
		case 4:
			out = append(out,
				[]string{row[0], row[1]},
				[]string{row[2], row[3]},
			)
		default:
			out = append(out, row)
		}
	}
	return out
}

// companyMergeRows joins the lines that continue the row above them.
//
// A cell too long for its column wraps into the next line: the rest of
// its text is there, and the cells that did not wrap are empty. The
// wrapped text belongs to the row above, not to a row of its own.
func companyMergeRows(rows [][]string) [][]string {
	out := make([][]string, 0, len(rows))
	for _, row := range rows {
		if companyEmptyRow(row) {
			// A line of nothing carries nothing.
			continue
		}
		if len(out) == 0 {
			out = append(out, row)
			continue
		}
		prev := out[len(out)-1]
		if !companyIsContinuation(prev, row) {
			out = append(out, row)
			continue
		}
		for i, cell := range row {
			if cell == "" || i >= len(prev) {
				continue
			}
			prev[i] = companyJoin(prev[i], cell)
		}
	}
	return out
}

// companyIsContinuation tells that a row continues the row above it.
//
// There are two ways a cell wraps: the text of the first column runs
// past the column and continues on the line below, or the text of a
// column further right does. What tells them apart from a row of its own
// is that the cells that did not wrap are empty.
func companyIsContinuation(prev, row []string) bool {
	if len(row) < 2 || len(prev) != len(row) {
		return false
	}
	filled := 0
	for _, cell := range row {
		if cell != "" {
			filled++
		}
	}
	if filled == 0 || filled == len(row) {
		return false
	}
	if filled == 1 && row[0] != "" {
		// Only the first column has text: it wrapped.
		return prev[0] != ""
	}
	if row[0] == "" {
		// The first column is empty: a column further right wrapped.
		for i, cell := range row {
			if cell != "" && prev[i] == "" {
				return false
			}
		}
		return true
	}
	return false
}

// companyEmptyRow tells that a row holds no text at all.
func companyEmptyRow(row []string) bool {
	for _, cell := range row {
		if cell != "" {
			return false
		}
	}
	return true
}

// companyCells splits a line of a table into its cells.
func companyCells(line string) []string {
	parts := strings.Split(line, companyCellEdge)
	// The first part is what stands before the first cell edge, and the
	// last is what stands after the closing one.
	cells := make([]string, 0, len(parts))
	for i, part := range parts[1:] {
		if i == len(parts)-2 && strings.HasSuffix(line, companyCellEdge) {
			break
		}
		cells = append(cells, strings.TrimSpace(part))
	}
	return cells
}

// companyHeading reads the heading of a section: the text between the
// first 【 and its 】, and whatever follows it.
//
// The brackets are three bytes each, so the line is read as runes: a
// byte offset would cut one in half.
func companyHeading(line string) (string, bool) {
	runes := []rune(line)
	if len(runes) == 0 || runes[0] != '【' {
		return "", false
	}
	end := -1
	for i, r := range runes {
		if r == '】' {
			end = i
			break
		}
	}
	if end < 0 {
		return "", false
	}
	title := strings.TrimSpace(string(runes[1:end]))
	if rest := strings.TrimSpace(string(runes[end+1:])); rest != "" {
		if title != "" {
			title += " "
		}
		title += rest
	}
	return title, true
}

// companyIsMarked tells that a line opens an item of its own: TDX
// marks those with a symbol, the way it marks the lines of a table.
func companyIsMarked(line string) bool {
	runes := []rune(line)
	if len(runes) == 0 {
		return false
	}
	switch runes[0] {
	case '★', '●', '◆', '■', '▲', '○':
		return true
	}
	return false
}

// companyJoin joins two pieces of a cell. TDX wraps the text of a cell
// where the column ends, so the pieces belong together; a piece that
// starts a new sentence starts a new line.
func companyJoin(prev, next string) string {
	if prev == "" {
		return next
	}
	if next == "" {
		return prev
	}
	if companyEndsSentence(prev) {
		return prev + "\n" + next
	}
	return prev + next
}

// companyEndsSentence tells that a piece of text ends a sentence.
func companyEndsSentence(text string) bool {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) == 0 {
		return false
	}
	switch runes[len(runes)-1] {
	case '。', '！', '？', '；', '：', '.', '!', '?', ';', ':':
		return true
	}
	return false
}

// isCompanyBorder tells that a line draws the border of a table.
func isCompanyBorder(line string) bool {
	if line == "" {
		return false
	}
	for _, r := range line {
		if !strings.ContainsRune(companyBoxChars, r) {
			return false
		}
	}
	return true
}
