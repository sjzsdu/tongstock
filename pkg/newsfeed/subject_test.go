package newsfeed

import (
	"fmt"
	"strings"
	"testing"
)

// 快讯标题开头的「财联社11月12日电，」要清掉，但正常断句的逗号不能切。
func TestStripHeadlineStamp(t *testing.T) {
	stamped := sanitizeHeadline("财联社11月12日电，香港交易所信息显示贝莱德增持中国铝业H股")
	if strings.HasPrefix(stamped, "财联社") || strings.Contains(stamped, "日电") {
		t.Errorf("flash stamp not stripped: %q", stamped)
	}
	if !strings.Contains(stamped, "贝莱德") {
		t.Errorf("content lost while stripping stamp: %q", stamped)
	}

	normal := sanitizeHeadline("【快讯】央行降准释放长期流动性，机构看好银行板块修复")
	if !strings.Contains(normal, "央行降准") {
		t.Errorf("legit comma wrongly treated as stamp: %q", normal)
	}
}

// 主语要选公司名，而不是「芯片」这类全窗高频词或「关口」这类同分短词。
func TestEventSubjectPrefersEntity(t *testing.T) {
	c := &Clusterer{config: DefaultClusterConfig()}
	cl := newNewsCluster()
	const title = "寒武纪涨超13% 收复1000元关口"
	for i := 0; i < 6; i++ {
		cl.add(&NewsItem{ID: fmt.Sprintf("a%d", i), Title: title}, []string{"寒武纪", "股价"}, nil, c.subjectTokens(title))
	}

	// 芯片占全窗 40%：不该成为主语；寒武纪 3%，才是主语
	groupDoc := map[string]int{"芯片": 120, "寒武纪": 9, "关口": 6}
	if got := c.eventSubject(cl, groupDoc, 300); got != "寒武纪" {
		t.Fatalf("want subject 寒武纪, got %q", got)
	}
}

// 同一主语被拆成的两条簇，在生成事件时折成一条，新闻 ID 不丢。
func TestBuildEventsFoldsSameSubjectClusters(t *testing.T) {
	c := &Clusterer{config: DefaultClusterConfig()}

	big := newNewsCluster()
	const bigTitle = "寒武纪涨超13% 收复1000元关口"
	for i := 0; i < 6; i++ {
		item := &NewsItem{ID: fmt.Sprintf("a%d", i), Source: SourceCaiLianShe, Title: bigTitle}
		big.add(item, []string{"寒武纪", "股价"}, nil, c.subjectTokens(bigTitle))
	}
	small := newNewsCluster()
	const smallTitle = "AI芯片概念持续走高 寒武纪涨超11%"
	for i := 0; i < 2; i++ {
		item := &NewsItem{ID: fmt.Sprintf("b%d", i), Source: SourceEastMoney, Title: smallTitle}
		small.add(item, []string{"芯片", "寒武纪"}, nil, c.subjectTokens(smallTitle))
	}

	events := c.buildEvents([]*newsCluster{big, small}, map[string]int{"芯片": 120, "寒武纪": 9}, 300)
	if len(events) != 1 {
		t.Fatalf("want 1 folded event, got %d", len(events))
	}
	if len(events[0].NewsItemIDs) != 8 {
		t.Fatalf("want 8 news ids after folding, got %d", len(events[0].NewsItemIDs))
	}
	if events[0].SourceCounts[string(SourceEastMoney)] != 2 {
		t.Errorf("source counts not merged: %v", events[0].SourceCounts)
	}
}
