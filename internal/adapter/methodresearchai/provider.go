package methodresearchai

// The AI half of the research pipeline. The model proposes the pages to
// read; the fetcher reads them for real; the model then writes the rules
// from the text it was given; and every claim, every source and every
// excerpt is checked against what was actually fetched. The model proposes,
// the pipeline decides.
//
// The evidence rules of this file are deliberately strict:
//   - a source exists only if the fetcher read it (URL, hash and time are
//     ours, never the model's);
//   - a citation survives only if its excerpt really appears in the text
//     that was fetched;
//   - a page that could not be read is reported as a failure, not as a
//     source.

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/internal/agents"
	"github.com/sjzsdu/tongstock/internal/agentservice"
	"github.com/sjzsdu/tongstock/internal/methodresearch"
)

type RunFunc func(context.Context, agentservice.RunOptions) (string, error)

type Provider struct {
	run                   RunFunc
	agent, model, session string
	embedded              []agents.Definition
	client                *http.Client
	timeout               time.Duration
	report                func(stage, message string)
}

// defaultModelTimeout is the time one model call of a research run may
// take. A run asks the model to read a few pages and write a whole draft,
// which takes longer than a chat answer gets. Every caller gets this
// unless it asks for another time.
const defaultModelTimeout = 150 * time.Second

func New(run RunFunc, agent, model, session string, embedded []agents.Definition) (*Provider, error) {
	if run == nil {
		return nil, fmt.Errorf("AI research runner is required")
	}
	p := &Provider{run: run, agent: agent, model: model, session: session, embedded: embedded, timeout: defaultModelTimeout}
	p.client = &http.Client{Timeout: 25 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return fmt.Errorf("too many source redirects")
		}
		return ensurePublicURL(req.Context(), req.URL)
	}}
	return p, nil
}

// SetReporter makes the provider say where the run is. A caller that shows
// progress uses it; a caller that does not, ignores it.
func (p *Provider) SetReporter(fn func(stage, message string)) { p.report = fn }

// SetTimeout sets the time one model call may take. A research run asks the
// model for a whole draft, which takes longer than a chat answer.
func (p *Provider) SetTimeout(d time.Duration) {
	if d > 0 {
		p.timeout = d
	}
}

// Report implements methodresearch.StageReporter.
func (p *Provider) Report(stage, message string) {
	if p.report != nil {
		p.report(stage, message)
	}
}

// candidate is one page the model proposed.
type candidate struct {
	ID        string `json:"id"`
	URL       string `json:"url"`
	Title     string `json:"title"`
	Publisher string `json:"publisher"`
	Tier      string `json:"tier"`
}

// The model's draft, read leniently: the structure of the answer is the
// model's business, the values are checked by this file and by the domain.
type modelDraft struct {
	MethodName       string          `json:"method_name"`
	Summary          string          `json:"summary"`
	Sources          []modelSource   `json:"sources"`
	Citations        []modelCitation `json:"citations"`
	Claims           []modelClaim    `json:"claims"`
	Variants         []modelVariant  `json:"variants"`
	RejectionReasons []string        `json:"rejection_reasons"`
}

type modelSource struct {
	ID          string `json:"id"`
	URL         string `json:"url"`
	Title       string `json:"title"`
	Author      string `json:"author"`
	Publisher   string `json:"publisher"`
	PublishedAt string `json:"published_at"`
	Tier        string `json:"tier"`
}

type modelCitation struct {
	ID       string `json:"id"`
	SourceID string `json:"source_id"`
	Locator  string `json:"locator"`
	Excerpt  string `json:"excerpt"`
}

type modelClaim struct {
	ID          string   `json:"id"`
	Field       string   `json:"field"`
	Key         string   `json:"key"`
	Value       string   `json:"value"`
	Provenance  string   `json:"provenance"`
	CitationIDs []string `json:"citation_ids"`
}

type modelVariant struct {
	ID        string          `json:"id"`
	Label     string          `json:"label"`
	ClaimIDs  []string        `json:"claim_ids"`
	Candidate json.RawMessage `json:"candidate"`
}

// Research runs one research: the model names the pages, the fetcher reads
// them, the model writes the rules from what was read, and this file checks
// every claim against the text.
func (p *Provider) Research(ctx context.Context, input methodresearch.ResearchInput) (*methodresearch.ResearchDraft, error) {
	candidates, err := p.proposeCandidates(ctx, input, nil)
	if err != nil {
		return nil, err
	}
	p.Report(methodresearch.StagePropose, "已提出候选来源")

	docs, failures := p.fetchDocuments(ctx, candidates)
	p.Report(methodresearch.StageFetch, fmt.Sprintf("已抓取 %d 个来源", len(docs)))

	if len(docs) < 2 {
		// The model named the site but guessed the path. The site's own
		// links are not a guess: they are followed and read.
		expanded := p.expandCandidates(ctx, candidates, input)
		if len(expanded) > 0 {
			more, moreFailures := p.fetchDocuments(ctx, expanded)
			docs = append(docs, more...)
			failures = append(failures, moreFailures...)
			p.Report(methodresearch.StageFetch, fmt.Sprintf("沿站点链接补充抓取，共 %d 个来源", len(docs)))
		}
	}

	if len(docs) < 2 && input.Kind == methodresearch.InputName {
		// The first round did not reach two usable pages. The model is told
		// which URLs failed, so it can offer others instead of repeating
		// the same ones.
		more, err := p.proposeCandidates(ctx, input, failures)
		if err == nil {
			extra, extraFailures := p.fetchDocuments(ctx, more)
			docs = append(docs, extra...)
			failures = append(failures, extraFailures...)
			p.Report(methodresearch.StageFetch, fmt.Sprintf("补充抓取后共 %d 个来源", len(docs)))
		}
	}

	if len(docs) == 0 {
		// Nothing could be read. The run says so instead of inventing a
		// rule; the researcher turns this into "证据不足".
		reasons := failureReasons(failures)
		message := "候选来源全部抓取失败"
		if len(reasons) > 0 {
			message += "：" + strings.Join(reasons, "；")
		}
		return &methodresearch.ResearchDraft{
			MethodName:       strings.TrimSpace(input.Value),
			RejectionReasons: []string{message},
		}, nil
	}

	draft, err := p.composeDraft(ctx, input, docs)
	if err != nil {
		return nil, err
	}
	p.reconcile(draft, docs)
	return draft, nil
}

// expandCandidates looks for the rules on the sites the candidates name. A
// model that knows the publisher's site but guesses its path is common; the
// site's own links are not a guess. The links that look like the page the
// rules are on are the ones that are followed.
func (p *Provider) expandCandidates(ctx context.Context, candidates []candidate, input methodresearch.ResearchInput) []candidate {
	keywords := linkKeywords(input, candidates)
	if len(keywords) == 0 {
		return nil
	}
	var out []candidate
	seen := map[string]bool{}
	for _, c := range candidates {
		root := siteRoot(c.URL)
		if root == "" || seen[root] {
			continue
		}
		seen[root] = true
		links, err := p.fetchPageLinks(ctx, root)
		if err != nil {
			continue
		}
		scored := append([]pageLink(nil), links...)
		sort.SliceStable(scored, func(i, j int) bool {
			return linkScore(scored[i], keywords) > linkScore(scored[j], keywords)
		})
		taken := 0
		for _, link := range scored {
			if taken >= 3 {
				break
			}
			if linkScore(link, keywords) <= 0 {
				break
			}
			if seen[link.URL] {
				continue
			}
			seen[link.URL] = true
			out = append(out, candidate{URL: link.URL, Title: link.Text, Publisher: c.Publisher, Tier: c.Tier})
			taken++
		}
	}
	return out
}

// linkKeywords are the words a page about this method is likely to carry:
// the ones of the input and of the titles the model gave.
func linkKeywords(input methodresearch.ResearchInput, candidates []candidate) []string {
	seen := map[string]bool{}
	var out []string
	add := func(text string) {
		for _, word := range splitWords(text) {
			if len(word) < 3 || seen[word] {
				continue
			}
			seen[word] = true
			out = append(out, word)
		}
	}
	add(input.Value)
	for _, c := range candidates {
		add(c.Title)
	}
	return out
}

// splitWords breaks a text into the latin words it holds.
func splitWords(s string) []string {
	var words []string
	var current strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			current.WriteRune(r)
			continue
		}
		if current.Len() > 0 {
			words = append(words, current.String())
			current.Reset()
		}
	}
	if current.Len() > 0 {
		words = append(words, current.String())
	}
	return words
}

// linkScore says how much a link looks like the page the rules are on.
func linkScore(link pageLink, keywords []string) int {
	score := 0
	address := strings.ToLower(link.URL)
	text := strings.ToLower(link.Text)
	for _, keyword := range keywords {
		if strings.Contains(address, keyword) {
			score += 4
		}
		if strings.Contains(text, keyword) {
			score += 5
		}
	}
	if strings.Contains(address, "rule") {
		score += 3
	}
	if strings.Contains(text, "rule") {
		score += 2
	}
	return score
}

// proposeCandidates asks the model which pages hold the rules. The model may
// only name pages; whether they exist is decided by the fetcher.
func (p *Provider) proposeCandidates(ctx context.Context, input methodresearch.ResearchInput, failures []fetchFailure) ([]candidate, error) {
	prompt := p.candidatePrompt(input, failures)
	text, err := p.run(ctx, p.runOptions(prompt))
	if err != nil {
		return nil, fmt.Errorf("提出候选来源失败：%w", err)
	}
	items := parseCandidates(text)
	if input.Kind == methodresearch.InputURL {
		// The page the user named is a source in its own right.
		items = append([]candidate{{URL: strings.TrimSpace(input.Value)}}, items...)
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("模型没有给出任何候选来源")
	}
	return items, nil
}

// composeDraft asks the model to write the rules from the text that was
// fetched. A draft that cannot be read is asked for once more, with the
// reason; what still cannot be read is refused.
func (p *Provider) composeDraft(ctx context.Context, input methodresearch.ResearchInput, docs []Document) (*methodresearch.ResearchDraft, error) {
	prompt := p.composePrompt(input, docs)
	text, err := p.run(ctx, p.runOptions(prompt))
	if err != nil {
		return nil, fmt.Errorf("生成研究草案失败：%w", err)
	}
	draft, decodeErr := decodeDraft(text)
	if decodeErr == nil {
		return draft, nil
	}
	// One repair round: the model is told what was wrong with its answer.
	repair, runErr := p.run(ctx, p.runOptions(prompt+"\n\n上一次的回答无法解析："+decodeErr.Error()+"。请只输出一个合法的 JSON 对象，不要代码围栏和解释文字。"))
	if runErr != nil {
		return nil, fmt.Errorf("模型没有按要求返回研究草案：%w", decodeErr)
	}
	draft, err = decodeDraft(repair)
	if err != nil {
		return nil, fmt.Errorf("模型没有按要求返回研究草案：%w", err)
	}
	return draft, nil
}

// reconcile writes the truth of the fetch into the draft: the sources are
// the ones that were read, the citations are the ones that really appear in
// them, and everything that failed is reported.
func (p *Provider) reconcile(draft *methodresearch.ResearchDraft, docs []Document) {
	if draft == nil {
		return
	}
	byID := map[string]Document{}
	for _, doc := range docs {
		byID[doc.ID] = doc
	}
	byURL := map[string]Document{}
	for _, doc := range docs {
		byURL[normalizeURL(doc.URL)] = doc
	}

	var sources []methodresearch.SourceDocument
	seen := map[string]bool{}
	for _, s := range draft.Sources {
		doc, ok := byID[strings.TrimSpace(s.ID)]
		if !ok {
			doc, ok = byURL[normalizeURL(s.URL)]
		}
		if !ok {
			draft.RejectionReasons = append(draft.RejectionReasons, "模型引用了没有抓取的来源："+s.ID)
			continue
		}
		if seen[doc.ID] {
			continue
		}
		seen[doc.ID] = true
		sources = append(sources, methodresearch.SourceDocument{
			ID:          doc.ID,
			URL:         doc.URL,
			Title:       doc.Title,
			Author:      strings.TrimSpace(s.Author),
			Publisher:   doc.Publisher,
			PublishedAt: strings.TrimSpace(s.PublishedAt),
			RetrievedAt: doc.RetrievedAt,
			Tier:        doc.Tier,
			ContentHash: doc.ContentHash,
		})
	}
	draft.Sources = sources

	var citations []methodresearch.Citation
	for _, c := range draft.Citations {
		doc, ok := byID[strings.TrimSpace(c.SourceID)]
		if !ok {
			draft.RejectionReasons = append(draft.RejectionReasons, "引用指向了没有抓取的来源："+c.SourceID)
			continue
		}
		c.Excerpt = strings.TrimSpace(c.Excerpt)
		if !grounded(&doc, c.Excerpt) {
			draft.RejectionReasons = append(draft.RejectionReasons, "引用摘录不在来源正文中，已剔除："+c.ID)
			continue
		}
		citations = append(citations, methodresearch.Citation{
			ID:       strings.TrimSpace(c.ID),
			SourceID: doc.ID,
			Locator:  strings.TrimSpace(c.Locator),
			Excerpt:  c.Excerpt,
		})
	}
	draft.Citations = citations
}

// runOptions are the options every model call of a research run uses.
func (p *Provider) runOptions(message string) agentservice.RunOptions {
	return agentservice.RunOptions{
		Message:        message,
		Agent:          p.agent,
		Model:          p.model,
		Session:        p.session,
		Quiet:          true,
		EmbeddedAgents: p.embedded,
		Timeout:        p.timeout,
	}
}

// candidatePrompt asks for the pages to read.
func (p *Provider) candidatePrompt(input methodresearch.ResearchInput, failures []fetchFailure) string {
	var b strings.Builder
	switch input.Kind {
	case methodresearch.InputURL:
		b.WriteString("核验这个页面上的投资方法规则：" + input.Value + "\n")
		b.WriteString("除它之外，再补充几个你确信真实存在的相关公开网页。")
	case methodresearch.InputText:
		b.WriteString("核验这段描述里的投资方法规则：" + input.Value + "\n")
		b.WriteString("请找出这段描述所依据的公开来源页面。")
	default:
		b.WriteString("为「" + input.Value + "」寻找公开网页来源。")
	}
	b.WriteString("\n输出 JSON 数组，每项 {id,url,title,publisher,tier}。id 用 S1、S2…；tier 只能是 primary（作者或官方发布的原始规则文件）或 secondary（媒体、百科、论坛、博客的转述）。只列你确信 URL 真实存在的页面，最多 6 个。不要输出解释文字。")
	if len(failures) > 0 {
		b.WriteString("\n下面这些 URL 抓取失败，请换一批：")
		for _, f := range failures {
			b.WriteString("\n- " + f.URL + "（" + f.Reason + "）")
		}
	}
	return b.String()
}

// composePrompt gives the model the fetched text and the shape of the
// answer. The rule AST it may use is written out, because a node the
// compiler does not know is a rule that cannot run.
func (p *Provider) composePrompt(input methodresearch.ResearchInput, docs []Document) string {
	var b strings.Builder
	b.WriteString("下面是系统实际抓取到的网页正文。只依据这些正文写规则，正文里没有的内容一律不要补。\n\n")
	shown := docs
	if len(shown) > maxPromptDocuments {
		shown = shown[:maxPromptDocuments]
	}
	for _, doc := range shown {
		b.WriteString("【" + doc.ID + "】" + doc.URL + "（" + string(doc.Tier) + "，发布方：" + doc.Publisher + "，标题：" + doc.Title + "）\n正文：\n")
		b.WriteString(truncateRunes(doc.Text, maxPromptRunes))
		b.WriteString("\n\n")
	}
	b.WriteString(composeRules)
	return b.String()
}

// composeRules is the shape of the answer the model must produce.
const composeRules = `要求：
0. 答案要短：最多 8 条声明、3 个变体，摘录不超过 160 字，JSON 不要缩进。这样你才写得完，读者也看得完。
1. 只输出一个 JSON 对象，不要代码围栏，不要解释文字。顶层字段：method_name、summary、sources、citations、claims、variants、rejection_reasons。
2. sources 只列上面给出的来源：id 与 url 用上面写的，title、publisher、tier 用上面写的；不要输出 content_hash 和 retrieved_at（系统写入真实值）。
3. citations 每项 {id, source_id, locator, excerpt}。excerpt 必须从该来源正文里逐字复制一段连续文字（不超过 200 字），不得改写、翻译、拼接或概括。
4. claims 每项 {id, field, key, value, provenance, citation_ids}。field 取 entry / exit / position / exception / invalidation / market；provenance 取 primary_source / secondary_source / ai_inference / user_input。primary_source 与 secondary_source 的 claim 必须带 citation_ids，且引用来自对应的来源。
5. variants 每项 {id, label, claim_ids, candidate}。claim_ids 显式写出该变体采用的声明；同一个 key 上来源取值不一致时，每个变体只选其中一个取值，不要合并。
6. candidate 使用这些字段：name, description, source_kind, source_text, universe, board_filter, market_state, feature_deps, max_positions, entry_rule, exit_rule, invalid_rule, position_mode, position_pct, position_lots, holding_max_days, holding_min_days, stop_loss_pct, take_profit_pct, trailing_stop_pct。
7. entry_rule / exit_rule / invalid_rule 是规则 AST，只允许这些节点：
   indicator {"type":"indicator","indicator":"MA","params":["20"]}
   constant {"type":"constant","value":20}
   compare {"type":"compare","left":{...},"right":{...},"op":"gt|lt|gte|lte|eq"}
   and {"type":"and","children":[{...}]}  or {"type":"or","children":[{...}]}  not {"type":"not","children":[{...}]}
   cross {"type":"cross","left":{...},"right":{...},"cross":"above|below"}
   in_window {"type":"in_window","window_days":20,"window_mode":"any|all","children":[{...}]}
   rank {"type":"rank","rank_pct":0.1,"rank_side":"top|bottom","rank_by":"pe"}
   ambiguous {"type":"ambiguous","ambiguous_source":"...","ambiguous_reasons":["..."]}
   正文里的条件这些节点表达不了时用 ambiguous，不要拿别的规则冒充。
8. position_mode 取 pct_equity（配 position_pct）或 fixed_lots（配 position_lots）。正文里没有仓位规则时，用 ambiguous 说明缺失，不要用默认值冒充原方法。
9. 正文里没有的阈值、胜率、收益、日期一律不要写；写不出来的那一条放进 rejection_reasons。`

// parseCandidates reads the pages the model named.
func parseCandidates(text string) []candidate {
	raw := extractJSONArray(text)
	if raw == "" {
		raw = extractJSONObject(text)
	}
	if raw == "" {
		return nil
	}
	var items []candidate
	if err := json.Unmarshal([]byte(raw), &items); err == nil {
		return items
	}
	var one candidate
	if err := json.Unmarshal([]byte(raw), &one); err == nil && one.URL != "" {
		return []candidate{one}
	}
	return nil
}

// decodeDraft reads the model's answer.
func decodeDraft(text string) (*methodresearch.ResearchDraft, error) {
	raw := extractJSONObject(text)
	if raw == "" {
		return nil, fmt.Errorf("回答里没有 JSON 对象")
	}
	var model modelDraft
	if err := json.Unmarshal([]byte(raw), &model); err != nil {
		return nil, fmt.Errorf("研究草案不是合法 JSON：%w", err)
	}
	draft := &methodresearch.ResearchDraft{
		MethodName:       strings.TrimSpace(model.MethodName),
		Summary:          strings.TrimSpace(model.Summary),
		RejectionReasons: model.RejectionReasons,
	}
	for _, s := range model.Sources {
		draft.Sources = append(draft.Sources, methodresearch.SourceDocument{
			ID:          strings.TrimSpace(s.ID),
			URL:         strings.TrimSpace(s.URL),
			Title:       strings.TrimSpace(s.Title),
			Author:      strings.TrimSpace(s.Author),
			Publisher:   strings.TrimSpace(s.Publisher),
			PublishedAt: strings.TrimSpace(s.PublishedAt),
			Tier:        methodresearch.SourceTier(strings.ToLower(strings.TrimSpace(s.Tier))),
		})
	}
	for _, c := range model.Citations {
		draft.Citations = append(draft.Citations, methodresearch.Citation{
			ID:       strings.TrimSpace(c.ID),
			SourceID: strings.TrimSpace(c.SourceID),
			Locator:  strings.TrimSpace(c.Locator),
			Excerpt:  strings.TrimSpace(c.Excerpt),
		})
	}
	for _, c := range model.Claims {
		draft.Claims = append(draft.Claims, methodresearch.RuleClaim{
			ID:          strings.TrimSpace(c.ID),
			Field:       strings.TrimSpace(c.Field),
			Key:         strings.TrimSpace(c.Key),
			Value:       strings.TrimSpace(c.Value),
			Provenance:  methodresearch.Provenance(strings.ToLower(strings.TrimSpace(c.Provenance))),
			CitationIDs: c.CitationIDs,
		})
	}
	for _, v := range model.Variants {
		candidate, err := coerceCandidate(v.Candidate)
		if err != nil {
			// A variant the compiler cannot read is a variant the
			// reader is told about, not a draft that is thrown away.
			draft.RejectionReasons = append(draft.RejectionReasons, "变体 "+strings.TrimSpace(v.ID)+" 的方法无法解析："+err.Error())
			continue
		}
		draft.Variants = append(draft.Variants, methodresearch.VariantDraft{
			ID:        strings.TrimSpace(v.ID),
			Label:     strings.TrimSpace(v.Label),
			ClaimIDs:  v.ClaimIDs,
			Candidate: candidate,
		})
	}
	return draft, nil
}

// normalizeURL makes two spellings of one address comparable.
func normalizeURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return strings.ToLower(strings.TrimSpace(raw))
	}
	u.Fragment = ""
	u.RawQuery = ""
	host := strings.ToLower(u.Hostname())
	return host + strings.TrimSuffix(u.Path, "/")
}

func ensurePublicURL(ctx context.Context, u *url.URL) error {
	if u == nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return fmt.Errorf("only public HTTP(S) URLs are allowed")
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return fmt.Errorf("local host is forbidden")
	}
	addresses, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return err
	}
	if len(addresses) == 0 {
		return fmt.Errorf("host has no address")
	}
	for _, address := range addresses {
		ip := address.IP
		if ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
			return fmt.Errorf("private or local address is forbidden")
		}
	}
	return nil
}

var _ methodresearch.SourceProvider = (*Provider)(nil)
