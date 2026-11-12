package newsfeed

import (
	"strings"
	"testing"
	"time"
)

// 回归测试：中文此前按单字切分，且合并分支用字节长度判断（永远为假），
// 结果关键词池里一个中文都没有，TOP10 标题全是「ai gpu」这类英文拼接。
func TestSegmentTextProducesChineseWords(t *testing.T) {
	tokens := segmentText("英伟达发布新一代GPU芯片，算力需求爆发")
	if len(tokens) == 0 {
		t.Fatal("segmentText returned no tokens")
	}
	joined := strings.Join(tokens, "|")
	for _, want := range []string{"英伟达", "芯片", "算力"} {
		if !strings.Contains(joined, want) {
			t.Errorf("want word %q in tokens, got %v", want, tokens)
		}
	}
	for _, token := range tokens {
		// 标点与空白不得成为 token
		if strings.ContainsAny(token, "，。、, ") {
			t.Errorf("punctuation leaked into tokens: %q", token)
		}
	}
}

func TestExtractKeywordsKeepsChineseDropsAsciiNoise(t *testing.T) {
	c := &Clusterer{config: DefaultClusterConfig()}
	base := time.Now().Add(-20 * time.Minute)

	var batch []*NewsItem
	for i := 0; i < 4; i++ {
		batch = append(batch, newsAt(
			"n"+string(rune('a'+i)),
			"英伟达新一代芯片量产 算力供应链持续紧张",
			"财联社11月12日讯 英伟达新一代芯片开始量产，算力供应链持续紧张 SH SZ ST",
			base.Add(time.Duration(i)*time.Minute),
		))
	}

	keywords, _ := c.extractKeywords(batch)
	if len(keywords) == 0 {
		t.Fatal("no keywords extracted from Chinese news")
	}
	joined := strings.Join(keywords, "|")
	for _, want := range []string{"英伟达", "算力"} {
		if !strings.Contains(joined, want) {
			t.Errorf("want keyword %q, got %v", want, keywords)
		}
	}
	for _, unwanted := range []string{"sh", "sz", "st"} {
		for _, kw := range keywords {
			if kw == unwanted {
				t.Errorf("ascii noise %q leaked into keywords: %v", unwanted, keywords)
			}
		}
	}
	// 单字中文不应进入关键词池
	for _, kw := range keywords {
		if len([]rune(kw)) == 1 && []rune(kw)[0] >= 0x4e00 && []rune(kw)[0] <= 0x9fff {
			t.Errorf("single chinese char leaked into keywords: %q", kw)
		}
	}
}

// 标题取簇内代表新闻的原标题：太短的标题被跳过，栏目前缀被清掉。
func TestPickLeadTitle(t *testing.T) {
	c := &Clusterer{config: DefaultClusterConfig()}
	base := time.Now().Add(-20 * time.Minute)
	news := []*NewsItem{
		{Title: "公告", PublishTime: base},
		{Title: "【快讯】央行降准释放长期流动性，机构看好银行板块修复", PublishTime: base.Add(time.Minute)},
		{Title: "OpenAI ships a new model for agents", PublishTime: base.Add(2 * time.Minute)},
	}
	keywords := []string{"央行", "降准", "流动性"}

	got := c.generateEventTitle(news, keywords)
	if !strings.Contains(got, "央行降准") {
		t.Fatalf("want lead headline about 央行降准, got %q", got)
	}
	if strings.HasPrefix(got, "【") {
		t.Errorf("bracket prefix should be stripped, got %q", got)
	}
	if runes := []rune(got); len(runes) > eventTitleMaxRunes {
		t.Errorf("title not clamped: %d runes", len(runes))
	}
}

func TestGenerateEventTitleFallsBackToKeywords(t *testing.T) {
	c := &Clusterer{config: DefaultClusterConfig()}
	// 只有过短的标题时无法选代表稿，回退到关键词拼接
	news := []*NewsItem{{Title: "公告"}}
	got := c.generateEventTitle(news, []string{"算力", "芯片"})
	if got != "算力 芯片" {
		t.Errorf("want keyword fallback, got %q", got)
	}
}

// 事件身份只看前两个关键词且与顺序无关：标题换了，同一话题仍然是同一条。
func TestIdentityKeyOf(t *testing.T) {
	cases := []struct {
		keywords []string
		want     string
	}{
		{[]string{"ai", "openai", "claude"}, "ai openai"},
		{[]string{"openai", "ai"}, "ai openai"}, // 顺序无关
		{[]string{"ai", "claude"}, "ai claude"}, // 尾词不同即不同话题
		{[]string{}, "央行降准释放长期流动性"},             // 无关键词时回退到标题
		{[]string{"算力", "算力", "芯片"}, "算力 芯片"},   // 去重后取前两个，按码点排序
	}
	for _, tc := range cases {
		got := identityKeyOf(tc.keywords, "央行降准释放长期流动性")
		if got != tc.want {
			t.Errorf("identityKeyOf(%v) = %q, want %q", tc.keywords, got, tc.want)
		}
	}
}

func TestSanitizeHeadline(t *testing.T) {
	if got := sanitizeHeadline("  【快讯】  央行  降准  "); got != "央行 降准" {
		t.Errorf("want collapsed + stripped, got %q", got)
	}
	long := strings.Repeat("算", 50)
	got := sanitizeHeadline(long)
	if runes := []rune(got); len(runes) != eventTitleMaxRunes {
		t.Errorf("want clamped to %d runes, got %d", eventTitleMaxRunes, len(runes))
	}
}
