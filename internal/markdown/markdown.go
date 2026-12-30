// Package markdown reads the Markdown an assistant writes and gives back
// the blocks a page can draw.
//
// The text a model writes is Markdown: headings, lists, tables, code and
// emphasis. A page that shows that text as it is shows the reader the
// markup instead of the words, so the words are read here and given back
// as blocks a desktop page knows how to draw.
package markdown

import (
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

// Kind is what a block of a text is.
type Kind int

const (
	// KindParagraph is a run of words.
	KindParagraph Kind = iota
	// KindHeading is a titled line.
	KindHeading
	// KindList is a list of items.
	KindList
	// KindQuote is a quoted passage.
	KindQuote
	// KindCode is a block of code.
	KindCode
	// KindTable is a table of rows.
	KindTable
	// KindRule is a horizontal line.
	KindRule
)

// Block is one block of a text.
type Block struct {
	// Kind is what the block is.
	Kind Kind
	// Level is the depth of a heading: 1 is the biggest.
	Level int
	// Spans are the words of a paragraph or of a heading.
	Spans []Span
	// Items are the items of a list or of a quote.
	Items []Item
	// Code is the text of a block of code.
	Code string
	// Lang is the language of a block of code.
	Lang string
	// Rows are the rows of a table; the first one is its header.
	Rows [][]Cell
}

// Item is one item of a list.
type Item struct {
	// Marker is what stands for the item: "•" or "1.".
	Marker string
	// Spans are the words of the item.
	Spans []Span
	// Children are the items under it.
	Children []Item
}

// Cell is one cell of a table.
type Cell struct {
	// Spans are the words of the cell.
	Spans []Span
}

// Span is a run of words with the marks that carry them.
type Span struct {
	// Text is the words themselves.
	Text string
	// Bold, Italic and Strike are the marks on the words.
	Bold   bool
	Italic bool
	Strike bool
	// Code says the words are code, written as the model wrote them.
	Code bool
	// Link is where the words point, when they are a link.
	Link string
}

// reader reads the Markdown the way the pages need it: the GitHub
// flavour, which is what the models write (tables, strike-through, task
// lists).
var reader = goldmark.New(goldmark.WithExtensions(extension.GFM))

// Parse reads the Markdown in src and gives the blocks it is made of.
func Parse(src string) []Block {
	src = strings.TrimSpace(src)
	if src == "" {
		return nil
	}
	source := []byte(src)
	doc := reader.Parser().Parse(text.NewReader(source))
	return blocks(doc, source)
}

// blocks reads the blocks of a node: the paragraphs, headings, lists and
// the rest a text is made of.
func blocks(node ast.Node, source []byte) []Block {
	var out []Block
	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
		switch n := child.(type) {
		case *ast.Heading:
			out = append(out, Block{Kind: KindHeading, Level: n.Level, Spans: spans(n, source)})
		case *ast.Paragraph:
			out = append(out, Block{Kind: KindParagraph, Spans: spans(n, source)})
		case *ast.TextBlock:
			out = append(out, Block{Kind: KindParagraph, Spans: spans(n, source)})
		case *ast.List:
			out = append(out, Block{Kind: KindList, Items: listItems(n, source)})
		case *ast.Blockquote:
			out = append(out, Block{Kind: KindQuote, Items: quoteItems(n, source)})
		case *ast.FencedCodeBlock:
			out = append(out, Block{
				Kind: KindCode,
				Code: string(n.Text(source)),
				Lang: strings.TrimSpace(string(n.Language(source))),
			})
		case *ast.CodeBlock:
			out = append(out, Block{Kind: KindCode, Code: string(n.Text(source))})
		case *ast.ThematicBreak:
			out = append(out, Block{Kind: KindRule})
		case *extast.Table:
			out = append(out, table(n, source))
		}
	}
	return out
}

// listItems reads the items of a list: the words of each one and the
// items under it.
func listItems(list *ast.List, source []byte) []Item {
	out := make([]Item, 0, list.ChildCount())
	number := list.Start
	for child := list.FirstChild(); child != nil; child = child.NextSibling() {
		item, ok := child.(*ast.ListItem)
		if !ok {
			continue
		}
		entry := Item{}
		if list.IsOrdered() {
			entry.Marker = strconv.Itoa(number) + "."
			number++
		} else {
			entry.Marker = "•"
		}
		for part := item.FirstChild(); part != nil; part = part.NextSibling() {
			switch v := part.(type) {
			case *ast.Paragraph:
				entry.Spans = append(entry.Spans, spans(v, source)...)
			case *ast.TextBlock:
				entry.Spans = append(entry.Spans, spans(v, source)...)
			case *ast.List:
				entry.Children = append(entry.Children, listItems(v, source)...)
			}
		}
		out = append(out, entry)
	}
	return out
}

// quoteItems reads a quoted passage: its paragraphs and the lists in it.
func quoteItems(node *ast.Blockquote, source []byte) []Item {
	var out []Item
	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
		switch v := child.(type) {
		case *ast.Paragraph:
			out = append(out, Item{Spans: spans(v, source)})
		case *ast.TextBlock:
			out = append(out, Item{Spans: spans(v, source)})
		case *ast.List:
			out = append(out, Item{Children: listItems(v, source)})
		}
	}
	return out
}

// table reads a table: its rows of cells, the header first.
func table(t *extast.Table, source []byte) Block {
	block := Block{Kind: KindTable}
	for row := t.FirstChild(); row != nil; row = row.NextSibling() {
		switch v := row.(type) {
		case *extast.TableHeader:
			block.Rows = append(block.Rows, tableCells(v, source))
		case *extast.TableRow:
			block.Rows = append(block.Rows, tableCells(v, source))
		}
	}
	return block
}

// tableCells reads the cells of one row of a table.
func tableCells(row ast.Node, source []byte) []Cell {
	cells := make([]Cell, 0, row.ChildCount())
	for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
		c, ok := cell.(*extast.TableCell)
		if !ok {
			continue
		}
		cells = append(cells, Cell{Spans: spans(c, source)})
	}
	return cells
}

// mark is what a run of words carries.
type mark struct {
	bold   bool
	italic bool
	strike bool
	code   bool
	link   string
}

// spans reads the words of a paragraph or of a heading, with the marks
// on them: the bold, the italic, the code and the links.
func spans(node ast.Node, source []byte) []Span {
	var out []Span
	var walk func(n ast.Node, m mark)
	walk = func(n ast.Node, m mark) {
		for child := n.FirstChild(); child != nil; child = child.NextSibling() {
			switch v := child.(type) {
			case *ast.Text:
				out = append(out, Span{
					Text:   textOf(v, source),
					Bold:   m.bold,
					Italic: m.italic,
					Strike: m.strike,
					Code:   m.code,
					Link:   m.link,
				})
			case *ast.String:
				out = append(out, Span{
					Text:   string(v.Value),
					Bold:   m.bold,
					Italic: m.italic,
					Strike: m.strike,
					Code:   m.code,
					Link:   m.link,
				})
			case *ast.Emphasis:
				next := m
				if v.Level >= 2 {
					next.bold = true
				} else {
					next.italic = true
				}
				walk(v, next)
			case *extast.Strikethrough:
				next := m
				next.strike = true
				walk(v, next)
			case *ast.CodeSpan:
				next := m
				next.code = true
				walk(v, next)
			case *ast.Link:
				next := m
				next.link = string(v.Destination)
				walk(v, next)
			case *ast.AutoLink:
				out = append(out, Span{
					Text:   string(v.Label(source)),
					Bold:   m.bold,
					Italic: m.italic,
					Strike: m.strike,
					Code:   m.code,
					Link:   string(v.URL(source)),
				})
			case *ast.Image:
				// The words of an image are its alternative text: an
				// image the page cannot draw still says what it was.
				walk(v, m)
			}
		}
	}
	walk(node, mark{})
	return out
}

// textOf is the text of a run of words: a line that ends softly becomes a
// space, a line that ends hard becomes a line of its own.
func textOf(node *ast.Text, source []byte) string {
	text := string(node.Value(source))
	switch {
	case node.HardLineBreak():
		text += "\n"
	case node.SoftLineBreak():
		text += " "
	}
	return text
}
