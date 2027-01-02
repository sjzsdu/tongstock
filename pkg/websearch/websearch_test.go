package websearch

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// fakeEngine answers with a fixed set of hits, or fails.
type fakeEngine struct {
	name      string
	hits      []Result
	err       error
	available bool
	calls     int
}

func (f *fakeEngine) Name() string { return f.name }

func (f *fakeEngine) Available() bool { return f.available }

func (f *fakeEngine) Search(_ context.Context, _ string, limit int) ([]Result, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	if limit > 0 && len(f.hits) > limit {
		return f.hits[:limit], nil
	}
	return f.hits, nil
}

// fakeFetcher answers with a fixed page.
type fakeFetcher struct {
	page Page
	err  error
}

func (f *fakeFetcher) Name() string { return "假页面" }

func (f *fakeFetcher) Available() bool { return true }

func (f *fakeFetcher) Fetch(_ context.Context, rawURL string) (Page, error) {
	if f.err != nil {
		return Page{}, f.err
	}
	page := f.page
	page.URL = rawURL
	return page, nil
}

func TestSearchReturnsTheHitsOfTheFirstEngineThatAnswers(t *testing.T) {
	first := &fakeEngine{
		name:      "第一",
		available: true,
		hits: []Result{
			{Title: "公告一", URL: "https://a.example.com/1"},
			{Title: "公告二", URL: "https://a.example.com/2"},
			{Title: "公告三", URL: "https://a.example.com/3"},
		},
	}
	second := &fakeEngine{
		name:      "第二",
		available: true,
		hits:      []Result{{Title: "新闻", URL: "https://b.example.com/1"}},
	}
	searcher := NewWith([]Engine{first, second}, nil, time.Second)

	results, err := searcher.Search(context.Background(), "茅台 分红", 3)
	if err != nil {
		t.Fatalf("搜索失败: %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("应返回 3 条，实际 %d 条: %+v", len(results), results)
	}
	if results[0].Title != "公告一" {
		t.Fatalf("第一条应来自第一个引擎，实际 %q", results[0].Title)
	}
	if results[0].Engine != "第一" {
		t.Fatalf("结果应记下引擎名，实际 %q", results[0].Engine)
	}
	if second.calls != 0 {
		t.Fatalf("够数时不该再问第二个引擎，实际问了 %d 次", second.calls)
	}
}

// TestSearchKeepsAskingWhileThereIsRoomLeft checks that a search that
// did not fill up the room is completed by the next engine.
func TestSearchKeepsAskingWhileThereIsRoomLeft(t *testing.T) {
	first := &fakeEngine{
		name:      "第一",
		available: true,
		hits:      []Result{{Title: "公告", URL: "https://a.example.com/1"}},
	}
	second := &fakeEngine{
		name:      "第二",
		available: true,
		hits:      []Result{{Title: "新闻", URL: "https://b.example.com/1"}},
	}
	searcher := NewWith([]Engine{first, second}, nil, time.Second)

	results, err := searcher.Search(context.Background(), "茅台 分红", 5)
	if err != nil {
		t.Fatalf("搜索失败: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("两个引擎的结果应合并，实际 %d 条: %+v", len(results), results)
	}
	if second.calls != 1 {
		t.Fatalf("没凑够时应该再问第二个引擎，实际问了 %d 次", second.calls)
	}
}

func TestSearchFallsBackToTheNextEngine(t *testing.T) {
	broken := &fakeEngine{name: "坏的", available: true, err: errors.New("连不上")}
	working := &fakeEngine{
		name:      "好的",
		available: true,
		hits:      []Result{{Title: "研报", URL: "https://c.example.com/1"}},
	}
	searcher := NewWith([]Engine{broken, working}, nil, time.Second)

	results, err := searcher.Search(context.Background(), "茅台", 5)
	if err != nil {
		t.Fatalf("搜索不该失败: %v", err)
	}
	if len(results) != 1 || results[0].Title != "研报" {
		t.Fatalf("应退回第二个引擎，实际 %+v", results)
	}
}

func TestSearchDropsTheSamePageTwice(t *testing.T) {
	engine := &fakeEngine{
		name:      "重复",
		available: true,
		hits: []Result{
			{Title: "一", URL: "https://a.example.com/x"},
			{Title: "二", URL: "https://a.example.com/x#部分"},
			{Title: "三", URL: "https://b.example.com/y"},
		},
	}
	searcher := NewWith([]Engine{engine}, nil, time.Second)

	results, err := searcher.Search(context.Background(), "茅台", 10)
	if err != nil {
		t.Fatalf("搜索失败: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("同一个页面只该留一条，实际 %d 条: %+v", len(results), results)
	}
}

func TestSearchRefusesAnEmptyQuery(t *testing.T) {
	searcher := NewWith(nil, nil, time.Second)
	if _, err := searcher.Search(context.Background(), "   ", 5); err == nil {
		t.Fatal("空关键词应该被拒绝")
	}
}

func TestSearchSaysWhyItFailed(t *testing.T) {
	broken := &fakeEngine{name: "坏的", available: true, err: errors.New("连接被拒绝")}
	searcher := NewWith([]Engine{broken}, nil, time.Second)

	_, err := searcher.Search(context.Background(), "茅台", 5)
	if err == nil {
		t.Fatal("全都失败时应该报错")
	}
	if !strings.Contains(err.Error(), "连接被拒绝") {
		t.Fatalf("报错应说明失败原因，实际 %q", err.Error())
	}
}

func TestSearchWithoutAnyEngineSaysSo(t *testing.T) {
	searcher := NewWith([]Engine{&fakeEngine{name: "没有", available: false}}, nil, time.Second)
	_, err := searcher.Search(context.Background(), "茅台", 5)
	if err == nil || !strings.Contains(err.Error(), "不可用") {
		t.Fatalf("没有可用通道时应说不可用，实际 %v", err)
	}
}

func TestFetchRefusesTheLocalNetwork(t *testing.T) {
	searcher := NewWith(nil, &fakeFetcher{page: Page{Text: "内容"}}, time.Second)
	for _, target := range []string{
		"http://127.0.0.1:8106/api/quote",
		"http://localhost:8080/",
		"http://192.168.1.10/",
		"file:///etc/passwd",
		"ftp://example.com/x",
	} {
		if _, err := searcher.Fetch(context.Background(), target, 100); err == nil {
			t.Fatalf("%s 应该被拒绝", target)
		}
	}
}

func TestFetchReadsThePage(t *testing.T) {
	fetcher := &fakeFetcher{page: Page{Title: "公告", Text: "每股派发现金红利 27.993 元"}}
	searcher := NewWith(nil, fetcher, time.Second)

	page, err := searcher.Fetch(context.Background(), "https://8.8.8.8/notice", 0)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if page.Title != "公告" {
		t.Fatalf("标题不对: %q", page.Title)
	}
	if !strings.Contains(page.Text, "27.993") {
		t.Fatalf("正文不对: %q", page.Text)
	}
}

func TestFetchTruncatesTheText(t *testing.T) {
	fetcher := &fakeFetcher{page: Page{Text: strings.Repeat("字", 100)}}
	searcher := NewWith(nil, fetcher, time.Second)

	page, err := searcher.Fetch(context.Background(), "https://8.8.8.8/notice", 10)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if !strings.Contains(page.Text, "已截断") {
		t.Fatalf("超长正文应被截断，实际 %q", page.Text)
	}
}

func TestIsPDFURLTellsAPDFFromAPage(t *testing.T) {
	if !isPDFURL("https://static.cninfo.com.cn/finalpage/2026-04-17/1225114720.PDF") {
		t.Fatal("这个地址是 PDF")
	}
	if isPDFURL("https://stock.10jqka.com.cn/20260621/c677595872.shtml") {
		t.Fatal("这个地址不是 PDF")
	}
	if isPDFURL("https://example.com/notice.pdf?x=1") == false {
		t.Fatal("带查询参数的 PDF 也算 PDF")
	}
}

func TestNormalizePDFTextJoinsTheBrokenChineseLines(t *testing.T) {
	got := normalizePDFText("贵\n州\n茅\n台\n股份\n有限公司")
	if got != "贵州茅台股份有限公司" {
		t.Fatalf("中文断行应被接上，实际 %q", got)
	}
	latin := normalizePDFText("Hello\nWorld")
	if latin != "Hello\nWorld" {
		t.Fatalf("英文换行应保留，实际 %q", latin)
	}
}

func TestExtractJSONReadsTheBrowserOutput(t *testing.T) {
	output := "some log line\nTONGSTOCK_JSON_V1:[{\"title\":\"公告\"}]\ntrailing"
	got := extractJSON(output)
	if got != "[{\"title\":\"公告\"}]" {
		t.Fatalf("取出的 JSON 不对: %q", got)
	}
	if extractJSON("没有标记") != "" {
		t.Fatal("没有标记时不该返回内容")
	}
}
