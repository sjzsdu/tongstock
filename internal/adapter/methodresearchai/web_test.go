package methodresearchai

import (
	"context"
	"strings"
	"testing"

	"github.com/sjzsdu/tongstock/internal/agentservice"
	"github.com/sjzsdu/tongstock/internal/methodresearch"
)

func TestExtractJSONArrayReadsAFencedList(t *testing.T) {
	got := extractJSONArray("结果如下\n```json\n[{\"url\":\"https://example.com/a\"},{\"url\":\"https://example.com/b\"}]\n```")
	if !strings.Contains(got, "example.com/b") {
		t.Fatalf("got %q", got)
	}
}

func TestExtractJSONObjectSurvivesProseAroundIt(t *testing.T) {
	got := extractJSONObject("这是我的答案：{\"method_name\":\"海龟交易法\",\"sources\":[]}  以上。")
	if got != `{"method_name":"海龟交易法","sources":[]}` {
		t.Fatalf("got %q", got)
	}
}

func TestGroundedFindsAQuoteAndRefusesAParaphrase(t *testing.T) {
	doc := &Document{Text: "System One buys on a 20-day breakout and exits on a 10-day breakout."}
	if !grounded(doc, "20-day breakout") {
		t.Fatal("a quote copied out of the page was not found")
	}
	if grounded(doc, "buys after twenty days of rising prices") {
		t.Fatal("a paraphrase was accepted as a quote")
	}
}

func TestNormalizeTierKeepsAPagePrimaryOnlyWhenThePublisherServesIt(t *testing.T) {
	if got := normalizeTier("primary", "www.tradervlog.com", "TurtleTrader"); got != methodresearch.TierSecondary {
		t.Fatalf("a blog calling itself the author is %q", got)
	}
	if got := normalizeTier("primary", "notturtletrader.example.com", "TurtleTrader"); got != methodresearch.TierSecondary {
		t.Fatalf("a host that only mentions the publisher is %q", got)
	}
	if got := normalizeTier("primary", "originalturtles.org", "originalturtles.org"); got != methodresearch.TierPrimary {
		t.Fatalf("the publisher's own page is %q", got)
	}
	if got := normalizeTier("nonsense", "example.com", "Example"); got != methodresearch.TierSecondary {
		t.Fatalf("an unknown tier is %q", got)
	}
}

func TestExtractTextRefusesABinaryPage(t *testing.T) {
	if _, ok := extractText("application/pdf", []byte("%PDF-1.4 binary")); ok {
		t.Fatal("a PDF was accepted as text")
	}
	text, ok := extractText("text/html; charset=utf-8", []byte("<html><body><p>Rule&nbsp;one</p><script>bad()</script></body></html>"))
	if !ok {
		t.Fatal("an HTML page was refused")
	}
	if !strings.Contains(text, "Rule one") {
		t.Fatalf("the text is %q", text)
	}
	if strings.Contains(text, "bad()") {
		t.Fatalf("the script survived: %q", text)
	}
}

func TestDecodeDraftKeepsWhatTheDomainCanRead(t *testing.T) {
	draft, err := decodeDraft(`{"method_name":"海龟交易法","summary":"规则集","sources":[{"id":"S1","url":"https://example.com/rules","title":"Rules","publisher":"Example","tier":"secondary","verification_status":"not_retrieved"}],"citations":[],"claims":[],"variants":[]}`)
	if err != nil {
		t.Fatal(err)
	}
	if draft.MethodName != "海龟交易法" || len(draft.Sources) != 1 {
		t.Fatalf("draft=%+v", draft)
	}
	if !draft.Sources[0].RetrievedAt.IsZero() {
		t.Fatal("the model filled in a retrieval time")
	}
	if draft.Sources[0].ContentHash != "" {
		t.Fatal("the model filled in a content hash")
	}
}

func TestProviderReportsTheStagesItRuns(t *testing.T) {
	provider, err := New(func(context.Context, agentservice.RunOptions) (string, error) { return "", nil }, "agent", "model", "session", nil)
	if err != nil {
		t.Fatal(err)
	}
	var stages []string
	provider.SetReporter(func(stage, message string) { stages = append(stages, stage) })
	provider.Report(methodresearch.StageFetch, "抓取正文")
	if len(stages) != 1 || stages[0] != methodresearch.StageFetch {
		t.Fatalf("stages=%v", stages)
	}
}
