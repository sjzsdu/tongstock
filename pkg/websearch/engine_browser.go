package websearch

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// jsonProtocolMarker is how a browser script hands its result back. The
// same marker the news sources use.
const jsonProtocolMarker = "TONGSTOCK_JSON_V1:"

// backtick is the character a JavaScript template literal is written
// with. It is spelled out here so the script template stays readable.
const backtick = "\x60"

// browserPlan is one search engine the browser engine drives.
type browserPlan struct {
	name      string
	searchURL string
	extractor string
}

// browserEngine searches through ego-browser, a real browser on the
// machine.
//
// A search engine that needs JavaScript, or that serves a different page
// to a bot, only answers a browser. ego-browser is already what the news
// sources use, so the binary is looked for the same way.
type browserEngine struct {
	bin     string
	plans   []browserPlan
	timeout time.Duration
}

// BrowserEngine returns the browser-backed search engine.
func BrowserEngine() *browserEngine {
	return &browserEngine{
		bin:     findEgoBrowser(),
		timeout: DefaultTimeout,
		plans: []browserPlan{
			{
				name:      "浏览器·必应",
				searchURL: "https://cn.bing.com/search?q=%s",
				extractor: bingExtractor,
			},
			{
				name:      "浏览器·360",
				searchURL: "https://www.so.com/s?q=%s",
				extractor: soExtractor,
			},
		},
	}
}

// Name is how the engine is reported to the user.
func (e *browserEngine) Name() string { return "浏览器" }

// Available says whether ego-browser is installed.
func (e *browserEngine) Available() bool { return e.bin != "" }

// Search runs the query in the browser, one engine after the other, and
// returns the first hits that come back.
func (e *browserEngine) Search(ctx context.Context, query string, limit int) ([]Result, error) {
	if e.bin == "" {
		return nil, fmt.Errorf("ego-browser 未安装或不在 PATH 中")
	}
	failures := make([]string, 0, len(e.plans))
	for _, plan := range e.plans {
		target := fmt.Sprintf(plan.searchURL, url.QueryEscape(query))
		script := fmt.Sprintf(searchScriptTemplate, target, plan.extractor)
		raw, err := e.run(ctx, script)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", plan.name, err))
			continue
		}
		hits, err := decodeResults(raw)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", plan.name, err))
			continue
		}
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

// Fetch opens the page in the browser and reads its rendered text.
func (e *browserEngine) Fetch(ctx context.Context, rawURL string) (Page, error) {
	if e.bin == "" {
		return Page{}, fmt.Errorf("ego-browser 未安装或不在 PATH 中")
	}
	script := fmt.Sprintf(fetchScriptTemplate, rawURL)
	raw, err := e.run(ctx, script)
	if err != nil {
		return Page{}, err
	}
	var payload struct {
		Title string "json:\"title\""
		Text  string "json:\"text\""
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return Page{}, fmt.Errorf("解析网页内容失败: %w", err)
	}
	return Page{Title: payload.Title, Text: payload.Text, Engine: e.Name()}, nil
}

// run hands the script to ego-browser and returns what it logged.
func (e *browserEngine) run(ctx context.Context, script string) (string, error) {
	runCtx, cancel := context.WithTimeout(ctx, e.timeout)
	defer cancel()
	cmd := exec.CommandContext(runCtx, e.bin, "nodejs")
	cmd.Stdin = strings.NewReader(script)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("ego-browser 执行失败: %w", err)
	}
	return extractJSON(string(output)), nil
}

// findEgoBrowser looks for ego-browser in PATH and in the places it is
// usually installed.
func findEgoBrowser() string {
	if path, err := exec.LookPath("ego-browser"); err == nil {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	candidates := []string{
		filepath.Join(home, ".local", "bin", "ego-browser"),
		filepath.Join(home, "go", "bin", "ego-browser"),
		"/usr/local/bin/ego-browser",
		"/opt/homebrew/bin/ego-browser",
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

// extractJSON takes the payload out of the browser output.
func extractJSON(output string) string {
	index := strings.LastIndex(output, jsonProtocolMarker)
	if index < 0 {
		return ""
	}
	payload := strings.TrimSpace(output[index+len(jsonProtocolMarker):])
	start := strings.IndexAny(payload, "[{")
	if start < 0 {
		return ""
	}
	depth := 0
	for i := start; i < len(payload); i++ {
		switch payload[i] {
		case '[', '{':
			depth++
		case ']', '}':
			depth--
		}
		if depth == 0 {
			return payload[start : i+1]
		}
	}
	return ""
}

// decodeResults reads the hits a browser script returned.
func decodeResults(raw string) ([]Result, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("浏览器没有返回结果")
	}
	var results []Result
	if err := json.Unmarshal([]byte(raw), &results); err != nil {
		return nil, fmt.Errorf("解析搜索结果失败: %w", err)
	}
	return results, nil
}

// searchScriptTemplate opens the search page and reads the hits out of
// the rendered DOM.
const searchScriptTemplate = "const task = await useOrCreateTaskSpace('tongstock web search')\n" +
	"await openOrReuseTab('%s', { wait: true, timeout: 20 })\n" +
	"await wait(2)\n" +
	"const data = await js(String.raw" + backtick + "%s" + backtick + ")\n" +
	"cliLog('TONGSTOCK_JSON_V1:' + data)\n"

// fetchScriptTemplate opens one page and reads its title and text.
const fetchScriptTemplate = "const task = await useOrCreateTaskSpace('tongstock web fetch')\n" +
	"await openOrReuseTab('%s', { wait: true, timeout: 20 })\n" +
	"await wait(2)\n" +
	"const data = await js(String.raw" + backtick + "(() => {\n" +
	"  const title = (document.title || '').trim()\n" +
	"  const body = document.body ? document.body.innerText : ''\n" +
	"  return JSON.stringify({ title: title, text: body })\n" +
	"})()" + backtick + ")\n" +
	"cliLog('TONGSTOCK_JSON_V1:' + data)\n"

// bingExtractor reads the hits of a Bing result page.
const bingExtractor = "(() => {\n" +
	"  const out = []\n" +
	"  const items = document.querySelectorAll('li.b_algo')\n" +
	"  for (const el of items) {\n" +
	"    const head = el.querySelector('h2')\n" +
	"    if (!head) continue\n" +
	"    const a = head.querySelector('a[href]')\n" +
	"    if (!a) continue\n" +
	"    const title = (a.innerText || '').trim()\n" +
	"    const url = a.href || ''\n" +
	"    if (!title || !url) continue\n" +
	"    let snippet = ''\n" +
	"    const cap = el.querySelector('.b_caption p, .b_lineclamp2, .b_algoSlug')\n" +
	"    if (cap) snippet = (cap.innerText || '').trim()\n" +
	"    out.push({ title: title, url: url, snippet: snippet })\n" +
	"  }\n" +
	"  return JSON.stringify(out)\n" +
	"})()"

// soExtractor reads the hits of a 360 result page.
const soExtractor = "(() => {\n" +
	"  const out = []\n" +
	"  const items = document.querySelectorAll('li.res-list')\n" +
	"  for (const el of items) {\n" +
	"    const head = el.querySelector('h3')\n" +
	"    if (!head) continue\n" +
	"    const a = head.querySelector('a[href]')\n" +
	"    if (!a) continue\n" +
	"    const title = (a.innerText || '').trim()\n" +
	"    if (!title) continue\n" +
	"    let url = a.href || ''\n" +
	"    const cite = el.querySelector('cite a[href]')\n" +
	"    if (cite && cite.href) url = cite.href\n" +
	"    if (!url) continue\n" +
	"    let snippet = ''\n" +
	"    const desc = el.querySelector('p.res-desc span[data-result-summary], p.res-desc')\n" +
	"    if (desc) snippet = (desc.innerText || '').trim()\n" +
	"    out.push({ title: title, url: url, snippet: snippet })\n" +
	"  }\n" +
	"  return JSON.stringify(out)\n" +
	"})()"
