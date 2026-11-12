package newsfeed

import (
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/go-ego/gse"
)

// segmenterOnce / segmenter 懒加载中文分词器。
//
// 词典走 go:embed 打进二进制（约 5MB），首次聚类时才加载，
// 加载耗时约 250ms、堆占用约 50MB（SkipSubSeg 关掉搜索模式子词表）。
// 之所以懒加载：只用资讯流的人不必为分词器付内存。
var (
	segmenterOnce sync.Once
	segmenter     *gse.Segmenter
)

// domainWords 是财经语境的补充词。
//
// 通用词典对个股、板块、宏观术语的切分不稳定——「英伟达」会被切成
// 「英 / 伟达」，「人形机器人」会被切成「人形 / 机器人」。这些词恰恰
// 是事件标题的主语，切错了整条热点就不可读，所以补进词典。
var domainWords = []string{
	// 公司与标的
	"英伟达", "英特尔", "台积电", "阿斯麦", "博通", "高通", "三星电子", "微软", "谷歌", "亚马逊",
	"甲骨文", "特斯拉", "华为", "小米", "比亚迪", "宁德时代", "中芯国际", "寒武纪", "工业富联", "立讯精密",
	"贵州茅台", "隆基绿能", "北方华创", "中际旭创", "新易盛", "沪电股份", "胜宏科技",
	// 政策与机构
	"美联储", "央行", "证监会", "国务院", "财政部", "发改委", "工信部", "国资委", "统计局",
	"上交所", "深交所", "北交所", "国常会", "政治局会议", "中央经济工作会议",
	"降准", "降息", "加息", "缩表", "扩表", "专项债", "特别国债", "逆回购", "中期借贷便利",
	// 产业与题材
	"人工智能", "大模型", "算力", "数据中心", "智算中心", "光模块", "液冷", "铜连接", "存储芯片",
	"半导体", "芯片", "晶圆", "先进封装", "载板", "国产替代", "人形机器人", "具身智能",
	"智能驾驶", "自动驾驶", "车路云", "低空经济", "商业航天", "卫星互联网", "固态电池",
	"储能", "光伏", "风电", "核电", "氢能", "稀土", "锂矿", "铜价", "原油", "集运", "航运", "造船",
	"军工", "稳定币", "数字货币", "区块链", "多模态", "智能体", "边缘计算",
	// 市场术语
	"可转债", "回购", "增持", "减持", "分红", "派息", "定增", "并购", "重组", "破发",
	"涨停", "跌停", "北向资金", "融资余额", "主力资金", "龙虎榜", "概念股", "沪指", "深成指",
	"创业板指", "科创50", "恒生指数", "纳斯达克",
}

// getSegmenter 返回中文分词器；词典加载失败时返回 nil，调用方退回字符切分。
func getSegmenter() *gse.Segmenter {
	segmenterOnce.Do(func() {
		var seg gse.Segmenter
		// 关掉搜索模式子词预计算，省约 50MB 堆：热点聚类只需要词，不需要子词。
		seg.SkipSubSeg = true
		if err := seg.LoadDictEmbed("zh_s"); err != nil {
			return
		}
		for _, word := range domainWords {
			_ = seg.AddToken(word, 100, "n")
		}
		seg.CalcToken()
		segmenter = &seg
	})
	return segmenter
}

// segmentText 把标题/摘要切成中英文候选词。
//
// 返回 nil 表示分词器不可用（例如二进制以 -tags ne 构建、未嵌入词典），
// 调用方应退回 fallbackTokenize。
func segmentText(text string) []string {
	seg := getSegmenter()
	if seg == nil {
		return nil
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}

	raw := seg.Cut(text, true)
	tokens := make([]string, 0, len(raw))
	for _, token := range raw {
		token = strings.TrimSpace(token)
		if token == "" || !hasWordRune(token) {
			continue
		}
		// 分词器会把英文统一小写，这里再兜一次，保证关键词大小写无关
		if isASCIIWord(token) {
			token = strings.ToLower(token)
		}
		tokens = append(tokens, token)
	}
	return tokens
}

// hasWordRune 判断 token 是否含至少一个文字/数字字符。
// 标点、空格、emoji 不是关键词，早期它们混进关键词池会拼出「·」这类标题。
func hasWordRune(token string) bool {
	for _, r := range token {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

func isASCIIWord(token string) bool {
	for _, r := range token {
		if r > unicode.MaxASCII {
			return false
		}
	}
	return token != ""
}

// fallbackTokenize 在分词器不可用时使用的字符级切分。
//
// 中文字符按 2-3 字合并：这是有损的近似（不遵守词边界），
// 但至少能产出多字关键词，不至于像此前那样把所有中文都当成单字丢掉。
func fallbackTokenize(text string) []string {
	var tokens []string
	var current []rune

	flush := func() {
		if len(current) > 0 {
			tokens = append(tokens, string(current))
			current = nil
		}
	}

	for _, r := range text {
		switch {
		case isChineseChar(r):
			flush()
			tokens = append(tokens, string(r))
		case isLetterOrDigit(r):
			current = append(current, r)
		default:
			flush()
		}
	}
	flush()

	result := make([]string, 0, len(tokens))
	for i := 0; i < len(tokens); i++ {
		token := tokens[i]
		if utf8.RuneCountInString(token) != 1 || !isChineseChar([]rune(token)[0]) {
			result = append(result, token)
			continue
		}
		// 合并相邻中文单字，最多三个
		combined := token
		for next := i + 1; next < len(tokens) && utf8.RuneCountInString(combined) < 3; next++ {
			runes := []rune(tokens[next])
			if len(runes) != 1 || !isChineseChar(runes[0]) {
				break
			}
			combined += tokens[next]
			i = next
		}
		result = append(result, combined)
	}
	return result
}
