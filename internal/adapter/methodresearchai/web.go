package methodresearchai

// The retrieval half of the research pipeline: the pages the AI proposed are
// fetched here, for real, and their text is what the rules must come from.
// Nothing in this file trusts the model. A URL the model made up fails the
// fetch, and a rule the model wrote that is not in the text it fetched never
// becomes a claim (see reconcile in provider.go).

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/sjzsdu/tongstock/internal/methodresearch"
)

const (
	// maxDocumentBytes is the largest body the fetcher reads. A page
	// bigger than this is not evidence, it is a download.
	maxDocumentBytes = 4 << 20
	// maxDocumentRunes is the largest text kept per document.
	maxDocumentRunes = 200000
	// maxPromptRunes is how much of a document goes into the model's
	// prompt. The rest stays in the document for the grounding check.
	maxPromptRunes = 6000
	// maxPromptDocuments is how many documents go into the model's prompt.
	// The rules of a method live in one or two pages; ten pages make the
	// answer slow and no better.
	maxPromptDocuments = 4
)

// Document is one source that was really fetched: the bytes, the hash of
// them, and the text the rules are allowed to come from.
type Document struct {
	ID          string
	URL         string
	Title       string
	Publisher   string
	Tier        methodresearch.SourceTier
	Text        string
	ContentHash string
	RetrievedAt time.Time
}

// fetchFailure is a page that could not be used, and why.
type fetchFailure struct {
	URL    string
	Reason string
}

// fetchDocuments fetches the candidate pages at the same time and returns
// the ones that worked plus the reason every other one failed. The reasons
// are reported to the reader: a source nobody can open is a source the
// result must not lean on.
func (p *Provider) fetchDocuments(ctx context.Context, candidates []candidate) ([]Document, []fetchFailure) {
	seen := map[string]bool{}
	unique := make([]candidate, 0, len(candidates))
	for _, c := range candidates {
		key := strings.TrimSpace(c.URL)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		unique = append(unique, c)
	}
	if len(unique) == 0 {
		return nil, nil
	}
	docs := make([]Document, len(unique))
	failures := make([]fetchFailure, len(unique))
	var wg sync.WaitGroup
	for i := range unique {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			doc, err := p.fetchDocument(ctx, unique[index])
			if err != nil {
				failures[index] = fetchFailure{URL: unique[index].URL, Reason: err.Error()}
				return
			}
			docs[index] = *doc
		}(i)
	}
	wg.Wait()
	out := make([]Document, 0, len(unique))
	var failed []fetchFailure
	for i := range unique {
		if docs[i].ContentHash == "" {
			failed = append(failed, failures[i])
			continue
		}
		// The ids are ours, not the model's: the model only has to answer
		// with the ids it was given.
		docs[i].ID = fmt.Sprintf("S%d", len(out)+1)
		out = append(out, docs[i])
	}
	return out, failed
}

// fetchDocument reads one page. A site answers to several spellings of
// its address, so the spellings are tried in turn. It refuses the
// addresses that are not the open web: a local or private address is
// never evidence.
func (p *Provider) fetchDocument(ctx context.Context, c candidate) (*Document, error) {
	variants := urlVariants(c.URL)
	if len(variants) == 0 {
		return nil, fmt.Errorf("没有 URL")
	}
	var lastErr error
	for _, variant := range variants {
		doc, err := p.fetchOne(ctx, c, variant)
		if err == nil {
			return doc, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

// fetchOne reads one address.
func (p *Provider) fetchOne(ctx context.Context, c candidate, raw string) (*Document, error) {
	body, contentType, err := p.fetchBody(ctx, raw)
	if err != nil {
		return nil, err
	}
	text, ok := extractText(contentType, body)
	if !ok {
		return nil, fmt.Errorf("不是文本页面（%s）", strings.TrimSpace(contentType))
	}
	if len([]rune(text)) < 200 {
		return nil, fmt.Errorf("正文过短（%d 字），不足以作为规则证据", len([]rune(text)))
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("URL 无法解析")
	}
	sum := sha256.Sum256(body)
	title := strings.TrimSpace(c.Title)
	if fromPage := pageTitle(body); fromPage != "" {
		title = fromPage
	}
	publisher := strings.TrimSpace(c.Publisher)
	if publisher == "" {
		publisher = u.Hostname()
	}
	return &Document{
		URL:         u.String(),
		Title:       title,
		Publisher:   publisher,
		Tier:        normalizeTier(c.Tier, u.Hostname(), publisher),
		Text:        text,
		ContentHash: fmt.Sprintf("%x", sum),
		RetrievedAt: time.Now().UTC(),
	}, nil
}

// fetchBody reads one address and returns its bytes.
func (p *Provider) fetchBody(ctx context.Context, raw string) ([]byte, string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, "", fmt.Errorf("URL 无法解析")
	}
	if err := ensurePublicURL(ctx, u); err != nil {
		return nil, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "TongStock-MethodResearch/1.0 (+source verification)")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,text/plain;q=0.9,*/*;q=0.5")
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("抓取失败：%s", err)
	}
	defer resp.Body.Close()
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxDocumentBytes+1))
	if readErr != nil {
		return nil, "", fmt.Errorf("读取正文失败：%s", readErr)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if len(body) == 0 {
		return nil, "", fmt.Errorf("正文为空")
	}
	if len(body) > maxDocumentBytes {
		return nil, "", fmt.Errorf("正文超过 4 MiB 证据上限")
	}
	return body, resp.Header.Get("Content-Type"), nil
}

// pageLink is one address a page points at, with the words it uses for it.
type pageLink struct {
	URL  string
	Text string
}

var anchorRe = regexp.MustCompile(`(?is)<a[^>]+href="([^"]+)"[^>]*>(.*?)</a>`)

// fetchPageLinks reads the addresses a page points at.
func (p *Provider) fetchPageLinks(ctx context.Context, rawURL string) ([]pageLink, error) {
	body, _, err := p.fetchBody(ctx, rawURL)
	if err != nil {
		return nil, err
	}
	var out []pageLink
	for _, match := range anchorRe.FindAllStringSubmatch(string(body), -1) {
		href := strings.TrimSpace(html.UnescapeString(match[1]))
		if href == "" || strings.HasPrefix(href, "#") || strings.HasPrefix(strings.ToLower(href), "javascript:") {
			continue
		}
		resolved, err := resolveURL(rawURL, href)
		if err != nil {
			continue
		}
		out = append(out, pageLink{URL: resolved, Text: collapseSpace(decodeEntities(tagRe.ReplaceAllString(match[2], " ")))})
	}
	return out, nil
}

// resolveURL turns a link of a page into the address it points at.
func resolveURL(base, href string) (string, error) {
	baseURL, err := url.Parse(strings.TrimSpace(base))
	if err != nil {
		return "", err
	}
	ref, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return "", err
	}
	resolved := baseURL.ResolveReference(ref)
	if resolved.Scheme != "http" && resolved.Scheme != "https" {
		return "", fmt.Errorf("not an http address")
	}
	return resolved.String(), nil
}

// siteRoot is the home page of the site an address belongs to.
func siteRoot(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	scheme := "https"
	if u.Scheme == "http" {
		scheme = "http"
	}
	return scheme + "://" + u.Host + "/"
}

// urlVariants are the spellings of one address a site may answer to: the
// one that was given, the other www form, the other scheme, and the
// trailing slash. A model that writes a nearly right address is common
// enough to be worth these tries.
func urlVariants(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	out := []string{trimmed}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" {
		return out
	}
	add := func(candidate string) {
		if candidate == "" {
			return
		}
		for _, existing := range out {
			if existing == candidate {
				return
			}
		}
		out = append(out, candidate)
	}
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	query := ""
	if u.RawQuery != "" {
		query = "?" + u.RawQuery
	}
	host := u.Host
	if strings.HasPrefix(strings.ToLower(host), "www.") {
		add(u.Scheme + "://" + strings.TrimPrefix(host, "www.") + path + query)
	} else {
		add(u.Scheme + "://www." + host + path + query)
	}
	if u.Scheme == "http" {
		add("https://" + host + path + query)
	}
	if !strings.HasSuffix(path, "/") {
		add(u.Scheme + "://" + host + path + "/" + query)
	}
	return out
}

// normalizeTier keeps a page's tier honest. A page may only be primary when
// the publisher it names is the site that serves it; a model that calls a
// blog the author's own page does not make it one. The publisher's name has
// to start the host: a site that merely mentions the publisher in its
// address is not the publisher.
func normalizeTier(tier, host, publisher string) methodresearch.SourceTier {
	value := strings.ToLower(strings.TrimSpace(tier))
	switch value {
	case "primary", "primary_source":
		if servesPublisher(host, publisher) {
			return methodresearch.TierPrimary
		}
		return methodresearch.TierSecondary
	default:
		return methodresearch.TierSecondary
	}
}

// servesPublisher tells whether the host belongs to the publisher.
func servesPublisher(host, publisher string) bool {
	name := normalizeEvidence(publisher)
	if name == "" {
		return false
	}
	site := normalizeEvidence(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(host)), "www."))
	return site != "" && strings.HasPrefix(site, name)
}

var (
	scriptBlockRe = regexp.MustCompile(`(?is)<(script|style|noscript|svg|head)[^>]*>.*?</(script|style|noscript|svg|head)>`)
	commentRe     = regexp.MustCompile(`(?s)<!--.*?-->`)
	tagRe         = regexp.MustCompile(`(?s)<[^>]*>`)
	titleRe       = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
)

// pageTitle is the title a page gives itself, when it gives one.
func pageTitle(body []byte) string {
	match := titleRe.FindSubmatch(body)
	if len(match) < 2 {
		return ""
	}
	return strings.TrimSpace(collapseSpace(string(match[1])))
}

// extractText turns a fetched body into the text a reader would see. A
// body that is not text (a PDF, an image) is not evidence this pipeline can
// read, so it is refused instead of being summarised by a model.
func extractText(contentType string, body []byte) (string, bool) {
	ctype := strings.ToLower(strings.TrimSpace(contentType))
	switch {
	case strings.Contains(ctype, "html"):
		return htmlText(body), true
	case strings.Contains(ctype, "json"), strings.Contains(ctype, "xml"), strings.Contains(ctype, "text/plain"):
		return truncateRunes(collapseSpace(string(body)), maxDocumentRunes), true
	case ctype == "":
		if bytes.Contains(body, []byte("<html")) || bytes.Contains(body, []byte("<body")) {
			return htmlText(body), true
		}
		return truncateRunes(collapseSpace(string(body)), maxDocumentRunes), true
	default:
		return "", false
	}
}

// htmlText strips the markup of a page and leaves its words.
func htmlText(body []byte) string {
	cleaned := scriptBlockRe.ReplaceAll(body, []byte(" "))
	cleaned = commentRe.ReplaceAll(cleaned, []byte(" "))
	cleaned = tagRe.ReplaceAll(cleaned, []byte(" "))
	return truncateRunes(collapseSpace(decodeEntities(string(cleaned))), maxDocumentRunes)
}

var entityReplacer = strings.NewReplacer(
	"&amp;", "&",
	"&lt;", "<",
	"&gt;", ">",
	"&quot;", "\"",
	"&#39;", "'",
	"&apos;", "'",
	"&nbsp;", " ",
	"&hellip;", "...",
	"&mdash;", "-",
	"&ndash;", "-",
	"&ldquo;", "\"",
	"&rdquo;", "\"",
	"&times;", "x",
)

// decodeEntities turns the entities a page writes into the characters they
// stand for, so that a rule quoted from the text matches the text itself.
func decodeEntities(s string) string {
	return entityReplacer.Replace(s)
}

// collapseSpace makes the whitespace of a page one space, so that a quote
// taken from the middle of a paragraph still matches the paragraph.
func collapseSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// truncateRunes keeps the first n runes of a text.
func truncateRunes(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n])
}

// grounded tells whether an excerpt really appears in the fetched text. The
// excerpt and the text are compared without punctuation and spacing, so that
// a quote copied out of the page is found, and a paraphrase is not.
func grounded(doc *Document, excerpt string) bool {
	if doc == nil {
		return false
	}
	needle := normalizeEvidence(excerpt)
	if needle == "" {
		return false
	}
	return strings.Contains(normalizeEvidence(doc.Text), needle)
}

// normalizeEvidence reduces a text to the characters that carry meaning.
func normalizeEvidence(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// failureReasons turns the failed pages into one line a reader can read.
func failureReasons(failures []fetchFailure) []string {
	out := make([]string, 0, len(failures))
	for _, f := range failures {
		if strings.TrimSpace(f.URL) == "" {
			continue
		}
		out = append(out, f.URL+"（"+f.Reason+"）")
	}
	return out
}
