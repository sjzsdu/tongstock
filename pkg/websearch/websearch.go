// Package websearch lets TongStock look things up on the internet.
//
// The assistant needs to check facts that live outside the app: a
// dividend announcement, a research report, a news story. Without this
// it can only repeat what it remembers, and a wrong dividend reading is
// worth a lot of money.
//
// Two engines are wired here, tried in this order:
//   - the browser engine drives ego-browser, a real browser on the
//     machine, so pages that need JavaScript or a session still answer;
//   - the HTTP engine talks to the search engine directly, so a search
//     still works when ego-browser is not installed.
//
// Both are read-only: they fetch pages and hand back text. Nothing here
// writes anywhere, and a page that points at the local network is
// refused (see ValidatePublicURL).
package websearch

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"path"
	"strings"
	"time"
)

const (
	// DefaultLimit is how many hits a search returns when the caller
	// does not ask for a number.
	DefaultLimit = 8
	// MaxLimit caps how many hits one search may return.
	MaxLimit = 20
	// DefaultTimeout bounds one search or one page read.
	DefaultTimeout = 30 * time.Second
	// MaxQueryLength is the longest query the search accepts.
	MaxQueryLength = 200
	// DefaultPageChars is how much text a page read returns.
	DefaultPageChars = 4000
	// MaxPageChars caps how much text one page read returns.
	MaxPageChars = 20000
)

// Result is one hit: what the page is called, where it is, and the
// sentence the search engine showed next to it.
type Result struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Snippet string `json:"snippet"`
	Engine  string `json:"engine,omitempty"`
}

// Page is one page read: its title and its readable text.
type Page struct {
	URL    string `json:"url"`
	Title  string `json:"title"`
	Text   string `json:"text"`
	Engine string `json:"engine,omitempty"`
}

// Engine is one way of looking something up on the internet.
type Engine interface {
	// Name is how the engine is reported to the user.
	Name() string
	// Available says whether the engine can run right now: a browser
	// engine whose binary is not installed is not available.
	Available() bool
	// Search returns the hits for one query.
	Search(ctx context.Context, query string, limit int) ([]Result, error)
}

// Fetcher reads the body of a page. The browser engine renders the
// page; the HTTP engine reads the served HTML.
type Fetcher interface {
	// Name is how the fetcher is reported to the user.
	Name() string
	// Available says whether the fetcher can run right now.
	Available() bool
	// Fetch returns the readable text of one page.
	Fetch(ctx context.Context, rawURL string) (Page, error)
}

// Searcher runs a query against the engines it was given.
type Searcher struct {
	engines []Engine
	fetcher Fetcher
	// fallback reads a page when the browser cannot: a PDF is the case
	// that matters, because a browser draws a PDF instead of handing
	// over its words.
	fallback Fetcher
	timeout  time.Duration
}

// New returns the default searcher: the browser engine first, the HTTP
// engine as the fallback.
func New() *Searcher {
	return &Searcher{
		engines:  []Engine{BrowserEngine(), HTTPEngine()},
		fetcher:  BrowserEngine(),
		fallback: HTTPEngine(),
		timeout:  DefaultTimeout,
	}
}

// NewWith returns a searcher over the engines and the fetcher it is
// given. A test passes its own.
func NewWith(engines []Engine, fetcher Fetcher, timeout time.Duration) *Searcher {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	return &Searcher{engines: engines, fetcher: fetcher, timeout: timeout}
}

// isPDFURL says whether the address points at a PDF.
func isPDFURL(rawURL string) bool {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	return strings.EqualFold(path.Ext(parsed.Path), ".pdf")
}

// Search looks the query up on the internet and returns the hits.
//
// The engines are tried in order and the first ones that answer fill the
// result; the search stops as soon as it has enough. When no engine
// answers, the reason each of them gave is returned: a search that
// silently returned nothing would read like "the internet has nothing on
// this", which is a different claim.
func (s *Searcher) Search(ctx context.Context, query string, limit int) ([]Result, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, errors.New("搜索关键词不能为空")
	}
	if len([]rune(query)) > MaxQueryLength {
		return nil, fmt.Errorf("搜索关键词过长（最多 %d 字）", MaxQueryLength)
	}
	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}

	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	results := make([]Result, 0, limit)
	seen := map[string]bool{}
	failures := make([]string, 0, len(s.engines))

	for _, engine := range s.engines {
		if engine == nil || !engine.Available() {
			continue
		}
		hits, err := engine.Search(ctx, query, limit)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", engine.Name(), err))
			continue
		}
		for _, hit := range hits {
			key := resultKey(hit)
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			hit.Engine = engine.Name()
			results = append(results, hit)
			if len(results) >= limit {
				return results, nil
			}
		}
	}

	if len(results) == 0 {
		if len(failures) > 0 {
			return nil, fmt.Errorf("联网搜索失败：%s", strings.Join(failures, "；"))
		}
		return nil, errors.New("联网搜索不可用：本机没有可用的搜索引擎通道")
	}
	return results, nil
}

// Fetch reads the readable text of one page.
func (s *Searcher) Fetch(ctx context.Context, rawURL string, maxChars int) (Page, error) {
	target, err := ValidatePublicURL(rawURL)
	if err != nil {
		return Page{}, err
	}
	if s.fetcher == nil || !s.fetcher.Available() {
		return Page{}, errors.New("读取网页不可用：本机没有可用的网页读取通道")
	}
	if maxChars <= 0 {
		maxChars = DefaultPageChars
	}
	if maxChars > MaxPageChars {
		maxChars = MaxPageChars
	}
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	fetcher := s.fetcher
	if isPDFURL(target.String()) && s.fallback != nil {
		// A browser draws a PDF; only a reader can hand over its words.
		fetcher = s.fallback
	}
	page, err := fetcher.Fetch(ctx, target.String())
	if err != nil {
		if fetcher == s.fallback || s.fallback == nil {
			return Page{}, err
		}
		page, err = s.fallback.Fetch(ctx, target.String())
		if err != nil {
			return Page{}, err
		}
	}
	if strings.TrimSpace(page.Text) == "" && fetcher != s.fallback && s.fallback != nil {
		if other, ferr := s.fallback.Fetch(ctx, target.String()); ferr == nil && strings.TrimSpace(other.Text) != "" {
			page = other
		}
	}
	page.URL = target.String()
	page.Text = truncateText(page.Text, maxChars)
	return page, nil
}

// ValidatePublicURL checks that the URL is one the assistant may read:
// http or https, and a host that points at a public address.
//
// A model that can fetch any URL can also reach the machine it runs on.
// The local network is refused on purpose: nothing in an A-share
// research tool needs it, and a tool that can read localhost is a tool
// that can be talked into reading it.
func ValidatePublicURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("网址不能为空")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("网址格式不对: %w", err)
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https":
	default:
		return nil, fmt.Errorf("只支持 http/https 网址，收到 %q", parsed.Scheme)
	}
	host := parsed.Hostname()
	if host == "" {
		return nil, errors.New("网址里没有主机名")
	}
	if isLocalHostName(host) {
		return nil, fmt.Errorf("不读取本机或内网地址：%s", host)
	}
	// A literal address is checked as an address: 127.0.0.1 and
	// 169.254.169.254 are refused however they were written.
	//
	// A name is checked as a name only. A resolver that answers with
	// proxy addresses (some VPN and proxy clients answer every domain
	// with one 198.18.x.x address) would make every public page look
	// like the local network, and the search would break for everyone
	// who uses one.
	if ip := net.ParseIP(host); ip != nil {
		if !isPublicIP(ip) {
			return nil, fmt.Errorf("不读取内网地址：%s", host)
		}
		return parsed, nil
	}
	return parsed, nil
}

// isLocalHostName says whether the host name points at this machine.
func isLocalHostName(host string) bool {
	lower := strings.ToLower(strings.TrimSuffix(host, "."))
	if lower == "localhost" || strings.HasSuffix(lower, ".localhost") {
		return true
	}
	if lower == "metadata" || lower == "metadata.google.internal" {
		return true
	}
	for _, suffix := range []string{".local", ".internal", ".home.arpa"} {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}
	return false
}

// isPublicIP says whether the address is one on the public internet.
func isPublicIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return false
	}
	// IPv6 unique local addresses (fc00::/7) are not covered by
	// IsPrivate on every Go version, so they are refused here too.
	if len(ip) == net.IPv6len && ip[0]&0xfe == 0xfc {
		return false
	}
	if v4 := ip.To4(); v4 != nil {
		if v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127 {
			// Carrier-grade NAT.
			return false
		}
	}
	return true
}

// resultKey is what makes two hits the same page.
func resultKey(hit Result) string {
	link := strings.TrimSpace(hit.URL)
	if link == "" {
		return ""
	}
	parsed, err := url.Parse(link)
	if err != nil {
		return link
	}
	parsed.Fragment = ""
	parsed.RawFragment = ""
	return strings.ToLower(parsed.String())
}

// truncateText cuts the text to the given number of characters.
func truncateText(text string, maxChars int) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) <= maxChars {
		return string(runes)
	}
	return string(runes[:maxChars]) + "…（已截断）"
}
