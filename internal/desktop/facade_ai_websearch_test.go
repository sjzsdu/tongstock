package desktop

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/sjzsdu/tongstock/internal/aisession"
	"github.com/sjzsdu/tongstock/internal/llm"
	"github.com/sjzsdu/tongstock/pkg/websearch"
)

// fakeSearchEngine answers a search with one hit.
type fakeSearchEngine struct{}

func (fakeSearchEngine) Name() string { return "假引擎" }

func (fakeSearchEngine) Available() bool { return true }

func (fakeSearchEngine) Search(_ context.Context, _ string, _ int) ([]websearch.Result, error) {
	return []websearch.Result{{
		Title:   "贵州茅台2025年年度权益分派实施公告",
		URL:     "https://www.cninfo.com.cn/notice.pdf",
		Snippet: "每股派发现金红利 27.993 元（含税）",
	}}, nil
}

// fakeSearchFetcher answers a page read.
type fakeSearchFetcher struct{}

func (fakeSearchFetcher) Name() string { return "假页面" }

func (fakeSearchFetcher) Available() bool { return true }

func (fakeSearchFetcher) Fetch(_ context.Context, rawURL string) (websearch.Page, error) {
	return websearch.Page{URL: rawURL, Title: "公告", Text: "每股派发现金红利 27.993 元"}, nil
}

// facadeWithSearch returns a facade whose assistant searches a fake
// engine instead of the internet.
func facadeWithSearch() *Facade {
	return &Facade{
		webSearch: websearch.NewWith([]websearch.Engine{fakeSearchEngine{}}, fakeSearchFetcher{}, time.Second),
	}
}

// TestTheAssistantHasToolsToLookThingsUpOnTheInternet checks that the
// assistant can search and read a page, and that both are read-only.
func TestTheAssistantHasToolsToLookThingsUpOnTheInternet(t *testing.T) {
	catalog := facadeWithSearch().aiToolCatalog()
	for _, name := range []string{"web_search", "web_fetch"} {
		tool, ok := catalog.Get(name)
		if !ok {
			t.Fatalf("工具 %s 应该存在", name)
		}
		if tool.Permission != aisession.PermRead {
			t.Fatalf("工具 %s 应该是只读，实际 %s", name, tool.Permission)
		}
		if tool.Title == "" || tool.Description == "" {
			t.Fatalf("工具 %s 应该有名字和说明", name)
		}
	}
}

// TestTheAssistantSearchesWhenTheModelAsksForIt runs a turn in which the
// model looks something up on the internet.
func TestTheAssistantSearchesWhenTheModelAsksForIt(t *testing.T) {
	provider := llm.NewFakeProvider("fake")
	provider.QueueComplete(llm.Response{
		ToolCalls: []llm.ToolCall{{
			ID:        "c1",
			Name:      "web_search",
			Arguments: json.RawMessage(`{"query":"贵州茅台 2025年度利润分配"}`),
		}},
	}, nil)
	provider.QueueComplete(llm.Response{Text: "公告写的是每股派 27.993 元。"}, nil)

	manager := aisession.NewManager(aisession.NewMemoryStore(), facadeWithSearch().aiToolCatalog(), provider)
	session, err := manager.Session(context.Background(), "")
	if err != nil {
		t.Fatalf("新建会话失败: %v", err)
	}
	result, err := manager.Turn(context.Background(), session, "上网核实茅台的分红口径", nil)
	if err != nil {
		t.Fatalf("运行一轮失败: %v", err)
	}
	if len(result.Calls) != 1 {
		t.Fatalf("应记录 1 次工具调用，实际 %d 次", len(result.Calls))
	}
	call := result.Calls[0]
	if call.Status != aisession.ToolStatusDone {
		t.Fatalf("工具调用应是 done，实际 %s（%s）", call.Status, call.Error)
	}
	if call.Name != "web_search" {
		t.Fatalf("调用的工具不对: %s", call.Name)
	}
	if !strings.Contains(call.Result, "27.993") {
		t.Fatalf("工具结果应带回搜到的内容，实际 %q", call.Result)
	}
}
