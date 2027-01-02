package websearch

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/ledongthuc/pdf"
	"golang.org/x/net/html"
)

// httpEngine talks to the search engine over plain HTTP.
//
// It is the fallback for a machine without ego-browser: the result page
// of a search engine is served HTML, so the hits can be read without a
// browser. It is more fragile than the browser engine — the layout of a
// search engine changes — so the browser engine is tried first.
type httpEngine struct {
	client *http.Client
	plans  []httpPlan
}

// httpPlan is one search engine the HTTP engine talks to.
type httpPlan struct {
	name      string
	searchURL string
	parse     func(doc *html.Node, base string) []Result
}

// HTTPEngine returns the HTTP-backed search engine.
func HTTPEngine() *httpEngine {
	return &httpEngine{
		client: &http.Client{
			Timeout:   20 * time.Second,
			Transport: &http.Transport{Proxy: http.ProxyFromEnvironment},
		},
		plans: []httpPlan{
			{name: "360搜索", searchURL: "https://www.so.com/s?q=%s", parse: parseSoResults},
			{name: "必应", searchURL: "https://cn.bing.com/search?q=%s", parse: parseBingResults},
		},
	}
}

// Name is how the engine is reported to the user.
func (e *httpEngine) Name() string { return "网页直连" }

// Available says whether the engine can run right now.
func (e *httpEngine) Available() bool { return true }

// Search asks the search engine for the query and reads the hits out of
// the served page.
func (e *httpEngine) Search(ctx context.Context, query string, limit int) ([]Result, error) {
	failures := make([]string, 0, len(e.plans))
	for _, plan := range e.plans {
		target := fmt.Sprintf(plan.searchURL, url.QueryEscape(query))
		doc, err := e.get(ctx, target)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", plan.name, err))
			continue
		}
		hits := plan.parse(doc, target)
		if len(hits) == 0 {
			continue
		}
		if limit > 0 && len(hits) > limit {
			hits = hits[:limit]
		}
		return hits, nil
	}
	if len(failures) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(failures, "；"))
	}
	return nil, nil
}

// Fetch reads a page over HTTP and keeps its readable text.
//
// A PDF is read with a PDF reader instead: the text of an announcement
// PDF is what the assistant is asked to check, and a browser cannot hand
// it over (the PDF viewer draws the page, it does not put the words in
// the document).
func (e *httpEngine) Fetch(ctx context.Context, rawURL string) (Page, error) {
	if isPDFURL(rawURL) {
		return e.fetchPDF(ctx, rawURL)
	}
	doc, err := e.get(ctx, rawURL)
	if err != nil {
		return Page{}, err
	}
	title := ""
	if head := findFirst(doc, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.Data == "title"
	}); head != nil {
		title = nodeText(head)
	}
	body := findFirst(doc, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.Data == "body"
	})
	text := ""
	if body != nil {
		text = visibleText(body)
	}
	return Page{Title: title, Text: text, Engine: e.Name()}, nil
}

// fetchPDF downloads a PDF and reads the text out of it.
func (e *httpEngine) fetchPDF(ctx context.Context, rawURL string) (Page, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return Page{}, err
	}
	req.Header.Set("User-Agent", browserUserAgent)
	resp, err := e.client.Do(req)
	if err != nil {
		return Page{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return Page{}, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 40<<20))
	if err != nil {
		return Page{}, err
	}
	text, err := extractPDFText(data)
	if err != nil {
		return Page{}, fmt.Errorf("读取 PDF 失败: %w", err)
	}
	return Page{Title: pdfTitle(rawURL), Text: text, Engine: e.Name()}, nil
}

// extractPDFText reads the words of a PDF.
func extractPDFText(data []byte) (string, error) {
	reader, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", err
	}
	text, err := reader.GetPlainText()
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if _, err := io.Copy(&b, text); err != nil {
		return "", err
	}
	if strings.TrimSpace(b.String()) == "" {
		return "", fmt.Errorf("这个 PDF 里没有读到文字（可能是扫描件）")
	}
	return normalizePDFText(b.String()), nil
}

// normalizePDFText joins the lines a Chinese PDF breaks between every
// character: "贵\n州\n茅\n台" is one word, and the model should read
// it as one word.
func normalizePDFText(text string) string {
	runes := []rune(text)
	var b strings.Builder
	for i := 0; i < len(runes); i++ {
		if runes[i] == '\n' && i > 0 && i+1 < len(runes) {
			if isCJKRune(runes[i-1]) && isCJKRune(runes[i+1]) {
				continue
			}
		}
		b.WriteRune(runes[i])
	}
	return b.String()
}

// isCJKRune says whether the rune is a Chinese character or the
// punctuation that goes with it.
func isCJKRune(r rune) bool {
	switch {
	case r >= 0x4E00 && r <= 0x9FFF:
		return true
	case r >= 0x3400 && r <= 0x4DBF:
		return true
	case r >= 0x3000 && r <= 0x303F:
		return true
	case r >= 0xFF00 && r <= 0xFFEF:
		return true
	}
	return false
}

// pdfTitle is the file name a PDF is known by.
func pdfTitle(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	name := path.Base(parsed.Path)
	return strings.TrimSuffix(name, ".pdf")
}

// get fetches one page and parses it as HTML.
func (e *httpEngine) get(ctx context.Context, target string) (*html.Node, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", browserUserAgent)
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	resp, err := e.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	doc, err := html.Parse(resp.Body)
	if err != nil {
		return nil, err
	}
	return doc, nil
}

// browserUserAgent is what the page is asked to believe.
const browserUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 " +
	"(KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"

// parseSoResults reads the hits of a 360 result page.
func parseSoResults(doc *html.Node, base string) []Result {
	items := findAll(doc, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.Data == "li" && hasClass(n, "res-list")
	})
	results := make([]Result, 0, len(items))
	for _, item := range items {
		head := findFirst(item, func(n *html.Node) bool {
			return n.Type == html.ElementNode && n.Data == "h3"
		})
		if head == nil {
			continue
		}
		link := findFirst(head, func(n *html.Node) bool {
			return n.Type == html.ElementNode && n.Data == "a" && attrValue(n, "href") != ""
		})
		if link == nil {
			continue
		}
		title := nodeText(link)
		linkURL := resolveURL(attrValue(link, "href"), base)
		if title == "" || linkURL == "" {
			continue
		}
		// 360 sometimes carries the real address in the attribute; the
		// href is then a redirect through so.com.
		if real := attrValue(link, "data-mdurl"); real != "" {
			if resolved := resolveURL(real, base); resolved != "" {
				linkURL = resolved
			}
		}
		if cite := findFirst(item, func(n *html.Node) bool {
			return n.Type == html.ElementNode && n.Data == "cite"
		}); cite != nil {
			if cited := findFirst(cite, func(n *html.Node) bool {
				return n.Type == html.ElementNode && n.Data == "a" && attrValue(n, "href") != ""
			}); cited != nil {
				if real := resolveURL(attrValue(cited, "href"), base); real != "" {
					linkURL = real
				}
			}
		}
		snippet := ""
		if desc := findFirst(item, func(n *html.Node) bool {
			return n.Type == html.ElementNode && n.Data == "p" && hasClass(n, "res-desc")
		}); desc != nil {
			snippet = nodeText(desc)
		}
		results = append(results, Result{Title: title, URL: linkURL, Snippet: snippet})
	}
	return results
}

// parseBingResults reads the hits of a Bing result page.
func parseBingResults(doc *html.Node, base string) []Result {
	items := findAll(doc, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.Data == "li" && hasClass(n, "b_algo")
	})
	results := make([]Result, 0, len(items))
	for _, item := range items {
		head := findFirst(item, func(n *html.Node) bool {
			return n.Type == html.ElementNode && n.Data == "h2"
		})
		if head == nil {
			continue
		}
		link := findFirst(head, func(n *html.Node) bool {
			return n.Type == html.ElementNode && n.Data == "a" && attrValue(n, "href") != ""
		})
		if link == nil {
			continue
		}
		title := nodeText(link)
		linkURL := resolveURL(attrValue(link, "href"), base)
		if title == "" || linkURL == "" {
			continue
		}
		snippet := ""
		if caption := findFirst(item, func(n *html.Node) bool {
			return n.Type == html.ElementNode && n.Data == "p"
		}); caption != nil {
			snippet = nodeText(caption)
		}
		results = append(results, Result{Title: title, URL: linkURL, Snippet: snippet})
	}
	return results
}

// visibleText is the text a reader would see: scripts, styles and the
// comments are dropped.
func visibleText(node *html.Node) string {
	var parts []string
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "script", "style", "noscript", "svg":
				return
			}
		}
		if n.Type == html.TextNode {
			if text := strings.TrimSpace(n.Data); text != "" {
				parts = append(parts, text)
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(node)
	return strings.Join(parts, "\n")
}

// nodeText is the text of a node, with its whitespace normalized.
func nodeText(node *html.Node) string {
	var b strings.Builder
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
			b.WriteString(" ")
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(node)
	return strings.Join(strings.Fields(b.String()), " ")
}

// attrValue reads an attribute of a node.
func attrValue(node *html.Node, name string) string {
	for _, attr := range node.Attr {
		if attr.Key == name {
			return attr.Val
		}
	}
	return ""
}

// hasClass says whether the node carries the class.
func hasClass(node *html.Node, class string) bool {
	for _, item := range strings.Fields(attrValue(node, "class")) {
		if item == class {
			return true
		}
	}
	return false
}

// findFirst returns the first node that matches, depth first.
func findFirst(node *html.Node, match func(*html.Node) bool) *html.Node {
	var found *html.Node
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if found != nil {
			return
		}
		if match(n) {
			found = n
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(node)
	return found
}

// findAll returns every node that matches, depth first.
func findAll(node *html.Node, match func(*html.Node) bool) []*html.Node {
	var found []*html.Node
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if match(n) {
			found = append(found, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(node)
	return found
}

// resolveURL turns a relative link into an absolute one.
func resolveURL(link, base string) string {
	parsed, err := url.Parse(link)
	if err != nil {
		return ""
	}
	baseURL, err := url.Parse(base)
	if err != nil {
		return link
	}
	return baseURL.ResolveReference(parsed).String()
}
