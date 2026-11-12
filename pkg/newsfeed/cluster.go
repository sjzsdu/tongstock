package newsfeed

import (
	"context"
	"crypto/sha256"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// refreshScanSize 是刷新热点事件时每次扫描的新闻条数。
// 聚类是 O(n²) 的关键词两两比对，一次吞下全库既有内存风险，
// 也拖慢刷新节奏；分页从最新往回扫，直到凑满一个时间窗口为止。
const refreshScanSize = 500

// ClusterConfig 聚类配置
type ClusterConfig struct {
	// KeywordMinFrequency 关键词最小出现频率
	KeywordMinFrequency int
	// CooccurrenceThreshold 共现阈值（两个关键词同时出现在多少条新闻中）
	CooccurrenceThreshold int
	// TimeWindow 时间窗口（分钟）
	TimeWindow int
	// SimilarityThreshold 相似度阈值（0-1）
	SimilarityThreshold float64
	// MinNewsCount 最小新闻数量
	MinNewsCount int
	// MaxEvents 最大事件数量
	MaxEvents int
}

// DefaultClusterConfig 默认聚类配置
func DefaultClusterConfig() ClusterConfig {
	return ClusterConfig{
		KeywordMinFrequency:   2,
		CooccurrenceThreshold: 1,
		TimeWindow:            60,
		SimilarityThreshold:   0.5,
		MinNewsCount:          2,
		MaxEvents:             20,
	}
}

// Clusterer 热点事件聚类器
type Clusterer struct {
	config ClusterConfig
	store  Store
	// ensureMu/lastEnsure 用于 EnsureHotEvents 的节流，避免并发重复聚类。
	ensureMu   sync.Mutex
	lastEnsure time.Time
}

// ensureCooldown 是两次「热点事件补建检查」之间的最小间隔。
// 聚类开销不小，列表页轮询不应每次都触发。
const ensureCooldown = 5 * time.Minute

// NewClusterer 创建聚类器
func NewClusterer(store Store, config ClusterConfig) *Clusterer {
	return &Clusterer{
		config: config,
		store:  store,
	}
}

// RefreshEvents 扫描最近的新闻并重建热点事件。
//
// 热点事件此前只能靠手动 POST /events/refresh 生成，页面上的「热点TOP10」
// 在没人调过这个接口时永远是空的。刷新流程本身与手动接口一致：
// 按时间窗口分组 → 提取关键词 → 聚类 → 生成事件 → 落库。
func (c *Clusterer) RefreshEvents(ctx context.Context) (int, error) {
	if c.store == nil {
		return 0, ErrStoreNotSet
	}

	news, err := c.scanRecentNews(ctx, c.config.TimeWindow)
	if err != nil {
		return 0, err
	}
	if len(news) == 0 {
		return 0, nil
	}

	events, err := c.Cluster(ctx, news)
	if err != nil {
		return 0, err
	}

	// 库里的同名旧事件会先合并进本轮事件再删除，确保同名事件只保留一条。
	events, err = c.mergeWithActiveEvents(ctx, events)
	if err != nil {
		return 0, err
	}

	saved := 0
	for _, event := range events {
		if err := c.store.SaveHotEvent(ctx, event); err != nil {
			return saved, err
		}
		saved++
	}
	return saved, nil
}

// mergeWithActiveEvents 把本轮事件与库里的活跃事件按标题对齐：
//   - 同名事件：把旧事件累积的新闻、平台计数、相关股票并入新事件后删除旧记录，
//     再落新事件，避免同名旧事件残留；
//   - 库里同名但本轮没再发现的事件：说明该话题最近没有新新闻，但事件窗口
//     远大于刷新扫描窗口，直接删除会造成话题闪断，保留。
func (c *Clusterer) mergeWithActiveEvents(ctx context.Context, events []*HotEvent) ([]*HotEvent, error) {
	active, err := c.store.GetHotEvents(ctx, HotEventFilter{
		Status: []EventStatus{EventStatusActive, EventStatusCooling},
		Limit:  100,
	})
	if err != nil {
		return nil, err
	}

	// 先按「身份键」索引本轮事件，再逐条处理旧事件。
	//
	// 身份键来自关键词，而不是标题：标题现在是簇内代表新闻的原标题，
	// 同一话题换个代表稿就换一次标题，用标题对齐会把同一话题堆成多条。
	byKey := make(map[string]*HotEvent, len(events))
	for _, event := range events {
		byKey[identityKeyOf(event.Keywords, event.Title)] = event
	}

	for _, old := range active.Items {
		current, ok := byKey[identityKeyOf(old.Keywords, old.Title)]
		if !ok {
			continue
		}
		detail, err := c.store.GetHotEventDetail(ctx, old.ID)
		if err != nil {
			// 旧详情读不到就直接覆盖：新事件是本次窗口的准确统计。
			if err := c.store.DeleteHotEvent(ctx, old.ID); err != nil {
				return nil, err
			}
			continue
		}
		current.mergeOlder(detail)
		if err := c.store.DeleteHotEvent(ctx, old.ID); err != nil {
			return nil, err
		}
	}

	return events, nil
}

// scanRecentNews 从最新一条新闻往回扫描，直到出现一条落在时间窗口之外的
// 新闻为止——窗口之外的新闻与窗口内的无法聚到同一个事件里，没必要继续读。
// FilterNews 按时间倒序返回，且排序键同时写进了 where，保证窗口判断可靠。
func (c *Clusterer) scanRecentNews(ctx context.Context, windowMinutes int) ([]*NewsItem, error) {
	var out []*NewsItem
	for page := 1; ; page++ {
		result, err := c.store.FilterNews(ctx, FeedFilter{
			SortBy:   "time",
			PageSize: refreshScanSize,
			PageNum:  page,
		})
		if err != nil {
			return out, err
		}
		if len(result.Items) == 0 {
			break
		}
		for i := range result.Items {
			summary := &result.Items[i]
			item, err := c.store.GetNewsByID(ctx, summary.ID)
			if err != nil {
				continue
			}
			if windowMinutes > 0 && time.Since(item.PublishTime) > time.Duration(windowMinutes)*time.Minute {
				return out, nil
			}
			out = append(out, item)
		}
		if len(result.Items) < refreshScanSize {
			break
		}
	}
	return out, nil
}

// Cluster 对新闻进行聚类，生成热点事件
func (c *Clusterer) Cluster(ctx context.Context, news []*NewsItem) ([]*HotEvent, error) {
	if len(news) == 0 {
		return []*HotEvent{}, nil
	}

	// 1. 按时间窗口分组
	groups := c.groupByTimeWindow(news)

	var allEvents []*HotEvent
	for _, group := range groups {
		// 2. 提取话题词表（文档频次过滤掉「芯片 / 科技」这类万能词）
		vocab, docCount := c.extractKeywords(group)
		if len(vocab) == 0 {
			continue
		}

		// 3. 按共享话题词把新闻聚成簇
		clusters := c.clusterNewsByKeywords(group, vocab)

		// 4. 同一主体被拆开的簇先合并，再生成热点事件
		allEvents = append(allEvents, c.buildEvents(clusters, docCount, len(group))...)
	}

	// 6. 去重事件
	allEvents = c.deduplicateEvents(allEvents)

	// 7. 排序并限制数量
	sort.Slice(allEvents, func(i, j int) bool {
		return allEvents[i].HotIndex > allEvents[j].HotIndex
	})

	if len(allEvents) > c.config.MaxEvents {
		allEvents = allEvents[:c.config.MaxEvents]
	}

	return allEvents, nil
}

// groupByTimeWindow 按时间窗口分组
func (c *Clusterer) groupByTimeWindow(news []*NewsItem) [][]*NewsItem {
	if len(news) == 0 {
		return [][]*NewsItem{}
	}

	// 按时间排序
	sorted := make([]*NewsItem, len(news))
	copy(sorted, news)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].PublishTime.Before(sorted[j].PublishTime)
	})

	var groups [][]*NewsItem
	currentGroup := []*NewsItem{sorted[0]}
	windowStart := sorted[0].PublishTime

	for i := 1; i < len(sorted); i++ {
		if sorted[i].PublishTime.Sub(windowStart).Minutes() <= float64(c.config.TimeWindow) {
			currentGroup = append(currentGroup, sorted[i])
		} else {
			groups = append(groups, currentGroup)
			currentGroup = []*NewsItem{sorted[i]}
			windowStart = sorted[i].PublishTime
		}
	}

	if len(currentGroup) > 0 {
		groups = append(groups, currentGroup)
	}

	return groups
}

// 关键词的「文档频次」上下限。
//
// 下限沿用 KeywordMinFrequency（至少在 2 条新闻里出现才算候选）。
// 上限是这次修中文分词后必须补的：中文里「芯片 / 科技 / 股份 / 涨超」
// 这类词几乎每条快讯都出现，而聚类是「共享关键词即连边」的传递闭包，
// 一个万能词就能把整窗新闻连成一个几百条的大团——线上就出现过
// 159 条新闻被聚成一条事件。规则是：在足够大的分组里，出现在超过
// 三成新闻中的词不承担区分话题的职责，直接排除出候选池。
const (
	maxKeywordDocRatio = 0.3
	maxKeywordDocGroup = 15
)

// extractKeywords 提取关键词
//
// 统计口径是「文档频次」（有多少条新闻提到了它），而不是出现次数：
// 一条新闻里重复十次同一个词，不代表这是个话题词。
func (c *Clusterer) extractKeywords(news []*NewsItem) ([]string, map[string]int) {
	docCount := make(map[string]int)
	// keywordOrder 记录关键词首次出现的顺序，同频时用于稳定排序。
	keywordOrder := make(map[string]int)
	order := 0

	for _, item := range news {
		seen := make(map[string]struct{}, 16)
		for _, kw := range c.tokenize(normalizeNewsText(item)) {
			kw = strings.ToLower(strings.TrimSpace(kw))
			// 按「字符数」而非字节数判断：单个汉字占 3 字节，
			// 用字节长度会把「日」「国」这类单字放进关键词池。
			if utf8.RuneCountInString(kw) < 2 || isStopWord(kw) || isPureDigits(kw) || isCodeToken(kw) {
				continue
			}
			if _, dup := seen[kw]; dup {
				continue
			}
			seen[kw] = struct{}{}
			if _, known := keywordOrder[kw]; !known {
				keywordOrder[kw] = order
				order++
			}
			docCount[kw]++
		}
	}

	maxDoc := 0
	if len(news) >= maxKeywordDocGroup {
		maxDoc = int(float64(len(news))*maxKeywordDocRatio) + 1
	}

	var keywords []string
	for kw, count := range docCount {
		if count < c.config.KeywordMinFrequency {
			continue
		}
		if maxDoc > 0 && count > maxDoc {
			continue
		}
		keywords = append(keywords, kw)
	}

	// 文档频次优先，同频按在新闻中首次出现的先后排：后者让关键词顺序
	// 贴近原文语序，也让排序不再依赖 map 遍历顺序。
	sort.Slice(keywords, func(i, j int) bool {
		if docCount[keywords[i]] != docCount[keywords[j]] {
			return docCount[keywords[i]] > docCount[keywords[j]]
		}
		return keywordOrder[keywords[i]] < keywordOrder[keywords[j]]
	})

	return keywords, docCount
}

// tokenize 中英文混合分词：中文交给词典分词器，英文沿用按空格切分。
//
// 此前是「中文按单字切 + 2~3 字硬拼」，而硬拼的分支判断写的是
// len(token)==1（Go 的 len 数的是字节，一个汉字占 3 字节），
// 于是合并永远不会发生；紧接着「字符数 >= 2」的过滤又把所有单字中文
// 丢掉，关键词池里最终只剩标题里的英文 token——这正是 TOP10 全是
// 「ai gpu」「opec oecd」的根因。
func (c *Clusterer) tokenize(text string) []string {
	if tokens := segmentText(text); tokens != nil {
		return tokens
	}
	return fallbackTokenize(text)
}

// isChineseChar 判断是否为中文字符
func isChineseChar(r rune) bool {
	return r >= '\u4e00' && r <= '\u9fff'
}

// isLetterOrDigit 判断是否为字母或数字
func isLetterOrDigit(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

// isPureDigits 过滤「29」「2026」这类纯数字词：日期与数字对热点命名没有意义。
func isPureDigits(word string) bool {
	for _, r := range word {
		if r < '0' || r > '9' {
			return false
		}
	}
	return len(word) > 0
}

// isCodeToken 过滤「20cm3」「7x24」「sz000408」这类代码型 token：
// 它们是标题里的规格/栏目/代码噪声，频次高、语义弱，混进事件标题
// 就成了「20cm3 20cm」这种不知所云的名字。
func isCodeToken(word string) bool {
	hasLetter, hasDigit := false, false
	for _, r := range word {
		switch {
		case r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z':
			hasLetter = true
		case r >= '0' && r <= '9':
			hasDigit = true
		}
	}
	// 字母数字混合的英文 token（如 20cm3、7x24、a50、b20）是型号/栏目
	// 噪声而非术语，拦截；纯英文（kkr、openai）与纯数字（已被
	// isPureDigits 拦截）不受影响。
	return hasLetter && hasDigit
}

// stopWords 是中文停用词：虚词、时间指代、无信息量的泛词。
// 提到包级变量而不是每次调用重建 map：extractKeywords 对每条新闻都要跑，
// 原来那种写法每次调用都要分配上百个 map 项。
var stopWords = map[string]bool{
	"的": true, "是": true, "在": true, "有": true, "和": true, "了": true, "我": true, "你": true, "他": true,
	"她": true, "它": true, "这": true, "那": true, "说": true, "看": true, "听": true, "想": true,
	"要": true, "会": true, "可以": true, "能": true, "不": true, "很": true, "也": true, "都": true,
	"就": true, "但": true, "因为": true, "所以": true, "如果": true, "虽然": true, "但是": true,
	"一个": true, "一些": true, "什么": true, "怎么": true, "为什么": true, "哪里": true, "时候": true,
	"今天": true, "明天": true, "昨天": true, "现在": true, "过去": true, "将来": true,
	// 资讯套话：出现在几乎每条快讯里，对区分话题没有作用
	"记者": true, "报道": true, "消息": true, "表示": true, "认为": true, "指出": true, "显示": true,
	"目前": true, "日前": true, "今日": true, "昨日": true, "本周": true, "上周": true, "今年": true,
	"去年": true, "预计": true, "相关": true, "影响": true, "情况": true, "方面": true, "工作": true,
	"进行": true, "已经": true, "以及": true, "通过": true, "对于": true, "关于": true, "其中": true,
	"同时": true, "此外": true, "另外": true, "以上": true, "以下": true, "左右": true, "期间": true,
	"公司": true, "集团": true, "有限公司": true, "亿元": true, "万元": true, "同比": true, "环比": true,
	// 地名与泛指：出现在各条快讯里，却不构成话题
	"中国": true, "我国": true, "国际": true, "国家": true, "全国": true, "全球": true, "海外": true,
	"北京": true, "上海": true, "深圳": true, "广州": true, "广东": true, "江苏": true, "浙江": true,
	"人民": true, "东方": true, "信息": true, "关系": true, "截至": true, "日电": true,
	// 行情形容与结构词：描述涨跌形态，不含话题信息
	"涨超": true, "涨逾": true, "跌超": true, "跌逾": true, "涨停": true, "跌停": true, "大涨": true,
	"大跌": true, "暴涨": true, "暴跌": true, "高开": true, "低开": true, "收涨": true, "收跌": true,
	"走强": true, "走弱": true, "拉升": true, "异动": true, "盘初": true, "尾盘": true, "早盘": true,
	"午盘": true, "收盘": true, "开盘": true, "新高": true, "新低": true, "再度": true, "概念": true,
	"板块": true, "指数": true, "业绩": true, "上市": true, "证券": true,
	// 媒体署名：已在正文里整段剔除，这里再兜一层，避免残留成为共同主语
	"财联社": true, "联社": true, "证券时报": true, "上证报": true, "中国证券报": true,
	"中证报": true, "华尔街见闻": true, "新华财经": true, "人民财讯": true, "央视": true,
	"新华社": true, "第一财经": true, "界面新闻": true, "新浪财经": true, "澎湃新闻": true,
	"证券日报": true, "经济观察报": true, "财新": true, "网讯": true, "讯": true, "电": true,
}

// newsSourceRe 匹配正文里常见的媒体署名，例如「财联社11月12日讯」。
//
// 署名会被分词灌进关键词池（「财联社」还常被切成「财联 / 联社」），
// 于是事件的 top 关键词里出现「联社」「东方」，跟话题毫无关系。
// 整段剔除再分词，比事后加停用词更干净。
var newsSourceRe = regexp.MustCompile(`财联社|证券时报|上海证券报|上证报|中国证券报|中证报|每日经济新闻|华尔街见闻|新华财经|人民财讯|央视新闻|新华社|第一财经|界面新闻|新浪财经|澎湃新闻|证券日报|21世纪经济报道|经济观察报|财新|东方财富`)

// normalizeNewsText 拼出用于分词的正文，并剔除媒体署名。
func normalizeNewsText(item *NewsItem) string {
	return newsSourceRe.ReplaceAllString(item.Title+" "+item.Summary, " ")
}

// asciiStopWords 是英文/代号型停用词。
//
// 此前停用词表只收中文虚词，ASCII 噪声全部放行，于是「sh / sz / st / hk /
// pc / app / pdf」这类交易所后缀、行情标签、栏目词稳稳占据关键词榜首，
// 拼出来的事件名就是「st sh」「dram sz」。
var asciiStopWords = map[string]bool{
	// 交易所与市场后缀
	"sh": true, "sz": true, "hk": true, "us": true, "cn": true, "bj": true, "jp": true, "uk": true, "eu": true,
	// 行情/交易标签
	"st": true, "pt": true, "pe": true, "pb": true,
	// 栏目与文件类型
	"pdf": true, "doc": true, "docx": true, "ppt": true, "xls": true, "xlsx": true,
	"html": true, "http": true, "https": true, "www": true, "com": true,
	// 客户端/产品线噪声
	"app": true, "pro": true, "plus": true, "max": true, "mini": true, "lite": true, "apk": true, "ios": true,
	// 高管头衔：从来不是话题主体
	"ceo": true, "cfo": true, "coo": true, "cto": true,
	// 来源站点的模板噪声
	"movctrl": true, "peek": true,
}

// isStopWord 判断是否为停用词
func isStopWord(word string) bool {
	if stopWords[word] {
		return true
	}
	if isASCIIWord(word) {
		return asciiStopWords[strings.ToLower(word)]
	}
	return false
}

// newsCluster 是按共享话题词聚到一起的一组新闻。
//
// 早期聚类是在「关键词共现图」上做传递闭包：任意两个词只要在一条新闻里
// 同时出现过就连边。英文时代勉强能用，换成中文分词后立刻塌了——
// 「芯片 / 科技 / 涨超」这类几乎每条快讯都出现的词是天然枢纽，一条边
// 就能把整窗 150 多条互不相干的新闻连成一个团。改成按新闻聚类后，
// 一条新闻要么属于某个话题，要么自成一簇，不再有传递膨胀。
type newsCluster struct {
	news          []*NewsItem
	keywordCounts map[string]int
	// titleCounts 只统计标题里出现的词。标题比正文短得多，主语词（「寒武纪」）
	// 在标题中的占比会明显高于全文占比，用它判断「是不是同一件事」更准。
	titleCounts map[string]int
	// subjectCounts 只统计标题里的中文主语候选词（2-8 字、非停用词），
	// 用来给事件定「主语」，让「AI芯片概念持续走高 寒武纪涨超11%」这类
	// 以英文开头的标题也能认出主语是寒武纪。
	subjectCounts map[string]int
	core          map[string]bool
}

func newNewsCluster() *newsCluster {
	return &newsCluster{
		keywordCounts: make(map[string]int),
		titleCounts:   make(map[string]int),
		subjectCounts: make(map[string]int),
		core:          make(map[string]bool),
	}
}

// absorb 把另一个簇并入当前簇（两簇的新闻集合本就互斥，无需按 ID 去重）。
func (cl *newsCluster) absorb(other *newsCluster) {
	cl.news = append(cl.news, other.news...)
	for word, count := range other.keywordCounts {
		cl.keywordCounts[word] += count
		cl.core[word] = true
	}
	for word, count := range other.titleCounts {
		cl.titleCounts[word] += count
	}
	for word, count := range other.subjectCounts {
		cl.subjectCounts[word] += count
	}
}

func (cl *newsCluster) add(item *NewsItem, keywords, titleKeywords, subjects []string) {
	cl.news = append(cl.news, item)
	for _, kw := range keywords {
		cl.keywordCounts[kw]++
		cl.core[kw] = true
	}
	for _, kw := range titleKeywords {
		cl.titleCounts[kw]++
	}
	for _, kw := range subjects {
		cl.subjectCounts[kw]++
	}
}

// keywords 返回簇内最具区分度的关键词：按「簇内文档频次」排序，
// 并剔除几乎所有成员都提到的普适词（它们定义的是语境，不是话题）。
func (cl *newsCluster) keywords(topN int, groupDocCount map[string]int, groupSize int) []string {
	list := cl.rankKeywords(groupDocCount, groupSize)
	out := make([]string, 0, topN)
	for _, e := range list {
		out = append(out, e.word)
		if len(out) == topN {
			break
		}
	}
	return out
}

// keywordEntry 是簇内关键词及其区分度评分。
type keywordEntry struct {
	word  string
	count int
	score float64
}

// rankKeywords 按「簇内专属度」排序关键词。
//
// 评分 = 簇内文档频次 × (1 - 该词在本轮窗口的文档占比)。这个口径处理了两个
// 极端：只在这簇里出现的词（寒武纪、洪通燃气）得分高，是全窗普遍存在的词
// （芯片、科技）得分被压低甚至排除；同时不会像「簇内频次占比过滤」那样把
// 整簇的主语误当成普适词扔掉——17 条寒武纪新闻里 15 条都提到寒武纪，
// 恰恰说明它才是话题。
func (cl *newsCluster) rankKeywords(groupDocCount map[string]int, groupSize int) []keywordEntry {
	type rawEntry struct {
		word  string
		count int
	}
	raw := make([]rawEntry, 0, len(cl.keywordCounts))
	for word, count := range cl.keywordCounts {
		raw = append(raw, rawEntry{word: word, count: count})
	}
	sort.Slice(raw, func(i, j int) bool {
		if raw[i].count != raw[j].count {
			return raw[i].count > raw[j].count
		}
		return raw[i].word < raw[j].word
	})

	entries := make([]keywordEntry, 0, len(raw))
	for _, e := range raw {
		ratio := 0.0
		if groupSize > 0 {
			ratio = float64(groupDocCount[e.word]) / float64(groupSize)
		}
		// 全窗都出现的词无法区分话题，直接排除
		if ratio >= 0.5 {
			continue
		}
		entries = append(entries, keywordEntry{
			word:  e.word,
			count: e.count,
			score: float64(e.count) * (1 - ratio),
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].score != entries[j].score {
			return entries[i].score > entries[j].score
		}
		return entries[i].count > entries[j].count
	})
	if len(entries) == 0 {
		// 全被排除说明整个窗口都在讲同一件事，退回原始排名
		for _, e := range raw {
			entries = append(entries, keywordEntry{word: e.word, count: e.count, score: float64(e.count)})
		}
	}
	return entries
}

// maxEventKeywords 事件保留的关键词数量：榜单与详情页都只展示前几个。
const maxEventKeywords = 8

// clusterNewsByKeywords 按共享话题词把新闻聚成簇。
//
// 判定「同属一个话题」用覆盖率而不是连通性：一条新闻的候选词里，
// 至少有一半落在同一个簇的核心词表里（且至少共享 2 个词）才算同簇。
// 只用 1 个词重合就合并，会把「都提到芯片、但讨论的是两家不同公司」
// 的新闻粘在一起，正是旧算法塌成巨簇的原因。
func (c *Clusterer) clusterNewsByKeywords(news []*NewsItem, vocab []string) []*newsCluster {
	type doc struct {
		item       *NewsItem
		words      []string
		titleWords []string
		subjects   []string
		lookup     map[string]bool
	}

	docs := make([]doc, 0, len(news))
	for _, item := range news {
		text := strings.ToLower(normalizeNewsText(item))
		words := make([]string, 0, maxEventKeywords)
		lookup := make(map[string]bool, maxEventKeywords)
		for _, kw := range vocab {
			if strings.Contains(text, kw) {
				words = append(words, kw)
				lookup[kw] = true
			}
		}
		if len(words) == 0 {
			continue
		}
		titleText := strings.ToLower(newsSourceRe.ReplaceAllString(item.Title, " "))
		titleWords := make([]string, 0, len(words))
		for _, kw := range words {
			if strings.Contains(titleText, kw) {
				titleWords = append(titleWords, kw)
			}
		}
		docs = append(docs, doc{
			item:       item,
			words:      words,
			titleWords: titleWords,
			subjects:   c.subjectTokens(item.Title),
			lookup:     lookup,
		})
	}

	// 先立簇的应该是信息量最大的新闻：命中词多、热度高的先成核心，
	// 后续新闻再向最贴近的簇靠拢。
	sort.SliceStable(docs, func(i, j int) bool {
		if len(docs[i].words) != len(docs[j].words) {
			return len(docs[i].words) > len(docs[j].words)
		}
		if docs[i].item.HotScore != docs[j].item.HotScore {
			return docs[i].item.HotScore > docs[j].item.HotScore
		}
		return docs[i].item.PublishTime.After(docs[j].item.PublishTime)
	})

	minShared := c.config.CooccurrenceThreshold
	if minShared < 2 {
		minShared = 2
	}
	threshold := c.config.SimilarityThreshold
	if threshold <= 0 || threshold > 1 {
		threshold = 0.5
	}

	var clusters []*newsCluster
	for _, d := range docs {
		bestIdx := -1
		bestScore := 0.0
		for i, cl := range clusters {
			shared := 0
			for _, kw := range d.words {
				if cl.core[kw] {
					shared++
				}
			}
			if shared < minShared {
				continue
			}
			denom := len(d.words)
			if len(cl.core) < denom {
				denom = len(cl.core)
			}
			score := float64(shared) / float64(denom)
			if score >= threshold && score > bestScore {
				bestIdx, bestScore = i, score
			}
		}
		if bestIdx < 0 {
			cl := newNewsCluster()
			cl.add(d.item, d.words, d.titleWords, d.subjects)
			clusters = append(clusters, cl)
			continue
		}
		clusters[bestIdx].add(d.item, d.words, d.titleWords, d.subjects)
	}

	return clusters
}

// buildEvents 把新闻簇转成热点事件
func (c *Clusterer) buildEvents(clusters []*newsCluster, groupDocCount map[string]int, groupSize int) []*HotEvent {
	merged := c.mergeSameSubjectClusters(clusters)

	// 同一主体的最后一道折叠：给每个簇算「主语」（标题里最突出的中文词），
	// 主语相同、或小簇里六成以上标题都提到大簇主语，就并进更大的那条事件。
	// 只用标题开头三个汉字不够：像「AI芯片概念持续走高 寒武纪涨超11%」以
	// 英文开头，主语仍应识别为寒武纪。
	type keptEvent struct {
		event   *HotEvent
		subject string
		size    int
	}
	var kept []keptEvent
	events := make([]*HotEvent, 0, len(merged))

	for _, cl := range merged {
		if len(cl.news) < c.config.MinNewsCount {
			continue
		}
		keywords := cl.keywords(maxEventKeywords, groupDocCount, groupSize)
		if len(keywords) == 0 {
			continue
		}
		subject := c.eventSubject(cl, groupDocCount, groupSize)

		duplicate := -1
		for i := range kept {
			k := &kept[i]
			// 只折叠明显更小的重复簇，等规模簇互相吞并会把榜单糊成一条
			if len(cl.news)*2 > k.size {
				continue
			}
			if subject != "" && subject == k.subject {
				duplicate = i
				break
			}
			if k.subject != "" && shareTitleMentions(cl.news, k.subject) >= 0.6 {
				duplicate = i
				break
			}
		}
		if duplicate >= 0 {
			absorbNewsIntoEvent(kept[duplicate].event, cl.news)
			continue
		}

		event := c.createEvent(cl.news, keywords)
		if subject == "" {
			subject = titleSubjectKey(event.Title)
		}
		kept = append(kept, keptEvent{event: event, subject: subject, size: len(cl.news)})
		events = append(events, event)
	}
	return events
}

// eventSubject 选出簇的主语：标题里出现次数 × (1 - 全窗文档占比) 最高的中文词。
// 全窗占比过高的词（「芯片」「科技」）不承担主语职责，避免把不同公司的簇判成同一件事。
func (c *Clusterer) eventSubject(cl *newsCluster, groupDocCount map[string]int, groupSize int) string {
	const maxSubjectDocRatio = 0.25
	best, bestScore := "", 0.0
	for word, count := range cl.subjectCounts {
		if count < 2 {
			continue
		}
		ratio := 0.0
		if groupSize > 0 {
			ratio = float64(groupDocCount[word]) / float64(groupSize)
		}
		if ratio >= maxSubjectDocRatio {
			continue
		}
		// 词长加权：标题里「寒武纪」和「关口」「收复」出现次数相同，
		// 但公司/主体名通常是 3-4 字的长词，2 字的动词短语不该抢主语。
		score := float64(count) * (1 - ratio) * (1 + 0.15*float64(utf8.RuneCountInString(word)))
		if score > bestScore || (score == bestScore && word < best) {
			best, bestScore = word, score
		}
	}
	return best
}

// subjectTokens 取标题里的中文主语候选词（2-8 字、非停用词）。
func (c *Clusterer) subjectTokens(title string) []string {
	// 先剔除「财联社」「证券时报」这类署名，否则它们会成为所有快讯的
	// 共同主语，把不同主题的快讯折成一条。
	title = newsSourceRe.ReplaceAllString(title, " ")
	seen := make(map[string]bool, 8)
	out := make([]string, 0, 8)
	for _, kw := range c.tokenize(title) {
		if seen[kw] || isStopWord(kw) || !isCJKWord(kw) {
			continue
		}
		if n := utf8.RuneCountInString(kw); n < 2 || n > 8 {
			continue
		}
		seen[kw] = true
		out = append(out, kw)
	}
	return out
}

// isCJKWord 判断是否全部由汉字组成（英文代号与含数字的型号不作主语）。
func isCJKWord(word string) bool {
	for _, r := range word {
		if r < 0x4E00 || r > 0x9FFF {
			return false
		}
	}
	return word != ""
}

// shareTitleMentions 返回标题提到 subject 的新闻占比。
func shareTitleMentions(news []*NewsItem, subject string) float64 {
	if len(news) == 0 || subject == "" {
		return 0
	}
	hits := 0
	for _, item := range news {
		if strings.Contains(item.Title, subject) {
			hits++
		}
	}
	return float64(hits) / float64(len(news))
}

// absorbNewsIntoEvent 把一簇新闻并进已有事件：补充新闻 ID、来源计数与相关股票。
func absorbNewsIntoEvent(event *HotEvent, news []*NewsItem) {
	seenIDs := make(map[string]bool, len(event.NewsItemIDs))
	for _, id := range event.NewsItemIDs {
		seenIDs[id] = true
	}
	for _, item := range news {
		if !seenIDs[item.ID] {
			seenIDs[item.ID] = true
			event.NewsItemIDs = append(event.NewsItemIDs, item.ID)
		}
		if event.SourceCounts == nil {
			event.SourceCounts = make(map[string]int, 4)
		}
		event.SourceCounts[string(item.Source)]++
		event.RelatedStocks = mergeStockLists(event.RelatedStocks, item.RelatedStocks)
	}
}

// mergeSameSubjectClusters 把「同一个主体被拆开」的零碎簇并回主簇。
//
// 覆盖率判定是按标题侧重点分簇的，于是同一只票的「涨破千元」「ETF 涨超」
// 「存货争议」会各成一簇，榜单里连出几条同题事件。这里只做单向折叠：
// 规模不到主簇一半的小簇，若与主簇共享 2 个以上「标题主语词」，就并进主簇。
// 为什么不做对称的并查集合并：等规模的两簇一旦合并就会继续向外吞并，
// 实测会把整窗 65 条新闻糊成一条。
const (
	mergeSubjectMinShare = 0.6
	mergeSubjectMinWords = 2
)

// sharedSubjectWords 返回两簇共同的标题主语词。
//
// 用标题而不是全文做分母：快讯正文里塞满了宏观描述，同一只票的故事在
// 全文中可能只占三成；但标题更聚焦，主题词往往过半。
func sharedSubjectWords(a, b *newsCluster) []string {
	var words []string
	for word, count := range a.titleCounts {
		if count < 2 || float64(count)/float64(len(a.news)) < mergeSubjectMinShare {
			continue
		}
		bCount := b.titleCounts[word]
		if bCount < 2 || float64(bCount)/float64(len(b.news)) < mergeSubjectMinShare {
			continue
		}
		words = append(words, word)
	}
	return words
}

func (c *Clusterer) mergeSameSubjectClusters(clusters []*newsCluster) []*newsCluster {
	sorted := make([]*newsCluster, len(clusters))
	copy(sorted, clusters)
	sort.SliceStable(sorted, func(i, j int) bool {
		return len(sorted[i].news) > len(sorted[j].news)
	})

	absorbed := make(map[*newsCluster]bool, len(sorted))
	for i := 0; i < len(sorted); i++ {
		if absorbed[sorted[i]] {
			continue
		}
		for j := i + 1; j < len(sorted); j++ {
			if absorbed[sorted[j]] {
				continue
			}
			// 只折叠明显更小的重复簇，避免等规模簇互相吞并
			if len(sorted[j].news)*2 > len(sorted[i].news) {
				continue
			}
			if len(sharedSubjectWords(sorted[i], sorted[j])) < mergeSubjectMinWords {
				continue
			}
			sorted[i].absorb(sorted[j])
			absorbed[sorted[j]] = true
			j = i // 主簇规模变了，后续判定从头再来
		}
	}

	merged := make([]*newsCluster, 0, len(sorted))
	for _, cl := range sorted {
		if !absorbed[cl] {
			merged = append(merged, cl)
		}
	}
	return merged
}

// titleSubjectKey 取标题开头的主语（前 3 个汉字），用于识别「同一家主语」。
// 标题以数字、英文或年份开头时返回空串：这类标题没有稳定的公司主语。
func titleSubjectKey(title string) string {
	rs := []rune(title)
	if len(rs) < 3 {
		return ""
	}
	for i := 0; i < 3; i++ {
		if rs[i] < 0x4E00 || rs[i] > 0x9FFF {
			return ""
		}
	}
	return string(rs[:3])
}

// mergeStockLists 合并两个股票代码列表（去重、保持顺序）。
func mergeStockLists(a, b []string) []string {
	seen := make(map[string]bool, len(a)+len(b))
	for _, code := range a {
		seen[code] = true
	}
	for _, code := range b {
		if seen[code] {
			continue
		}
		seen[code] = true
		a = append(a, code)
	}
	return a
}

// createEvent 创建热点事件
func (c *Clusterer) createEvent(news []*NewsItem, keywords []string) *HotEvent {
	// 生成事件标题（展示用，取簇内代表新闻的原标题）
	title := c.generateEventTitle(news, keywords)

	// 统计各平台提及次数
	sourceCounts := make(map[string]int)
	for _, item := range news {
		sourceCounts[string(item.Source)]++
	}

	// 提取相关股票
	relatedStocks := make(map[string]bool)
	for _, item := range news {
		for _, code := range item.RelatedStocks {
			relatedStocks[code] = true
		}
	}

	stocksList := make([]string, 0, len(relatedStocks))
	for code := range relatedStocks {
		stocksList = append(stocksList, code)
	}

	// 计算热度指数
	hotIndex := c.calculateHotIndex(news, keywords, sourceCounts)

	// 收集新闻ID
	newsItemIDs := make([]string, 0, len(news))
	for _, item := range news {
		newsItemIDs = append(newsItemIDs, item.ID)
	}

	return &HotEvent{
		ID:            "event_" + c.eventSignature(identityKeyOf(keywords, title)),
		Title:         title,
		Keywords:      keywords,
		RelatedStocks: stocksList,
		HotIndex:      hotIndex,
		SourceCounts:  sourceCounts,
		NewsItemIDs:   newsItemIDs,
		Status:        EventStatusActive,
		CreatedAt:     time.Now(),
		UpdatedAt:     time.Now(),
	}
}

// generateEventTitle 生成事件标题。
//
// 用簇内「最像标题的那条新闻」的原标题，而不是把两个关键词拼起来——
// 关键词是聚类用的 token，拼出来是「ai gpu」「opec oecd」这种没人读得懂的
// 字面组合，而资讯本身自带可读的中文标题。代表稿的挑选见 pickLeadTitle。
// 标题只负责展示，事件身份由 identityKeyOf 从关键词推导（见 createEvent）。
func (c *Clusterer) generateEventTitle(news []*NewsItem, keywords []string) string {
	if lead := c.pickLeadTitle(news, keywords); lead != "" {
		return lead
	}
	if len(keywords) >= 2 {
		return keywords[0] + " " + keywords[1]
	} else if len(keywords) == 1 {
		return keywords[0]
	}
	return "未知事件"
}

// 代表稿的取舍参数：太短的标题（「公告」）没有信息量，太长的（连续公告全文）
// 在榜单里放不下，都排除在候选之外；最终展示时再截到 eventTitleMaxRunes。
const (
	leadTitleMinRunes  = 8
	leadTitleMaxRunes  = 60
	eventTitleMaxRunes = 42
)

// pickLeadTitle 从簇内挑一条最适合当事件标题的新闻标题。
//
// 打分 = 新闻热度 + 命中簇关键词的数量（命中越多，越能代表这个话题），
// 同分取更晚发布的那条。候选还要满足长度区间，否则回退到下一名。
func (c *Clusterer) pickLeadTitle(news []*NewsItem, keywords []string) string {
	best := ""
	bestScore := -1.0
	var bestTime time.Time

	for _, item := range news {
		headline := sanitizeHeadline(item.Title)
		if headline == "" {
			continue
		}
		runes := utf8.RuneCountInString(headline)
		if runes < leadTitleMinRunes || runes > leadTitleMaxRunes {
			continue
		}
		score := float64(item.HotScore)
		lower := strings.ToLower(headline)
		for _, kw := range keywords {
			if kw != "" && strings.Contains(lower, kw) {
				score += 10
			}
		}
		// 同分优先取更晚发布、标题更接近簇关键词的那条
		if score > bestScore || (score == bestScore && item.PublishTime.After(bestTime)) {
			best = headline
			bestScore = score
			bestTime = item.PublishTime
		}
	}
	return best
}

// sanitizeHeadline 清理资讯标题里的排版噪声：首尾空白、【快讯】这类栏目前缀、
// 连续空格与换行。不改变标题语义，只让它适合放进榜单一行。
var headlinePrefixes = []string{
	"热点刚刚，", "热点刚刚：", "热点刚刚 ", "刚刚，", "刚刚：", "刚刚 ",
	"热点，", "热点：", "热点 ", "快讯，", "快讯：", "快讯 ", "独家：", "独家 ", "重磅！", "重磅，", "突发：",
}

func sanitizeHeadline(title string) string {
	title = strings.Join(strings.Fields(title), " ")
	title = stripHeadlineStamp(title)
	// 去掉「热点刚刚，」这类站点自带的栏目前缀：留着会让不同新闻的主语
	// 从同一个前缀开始，按主语折叠时反而认不出它们讲的是同一件事。
	trimmed := strings.TrimSpace(title)
	for {
		hit := false
		for _, prefix := range headlinePrefixes {
			if strings.HasPrefix(trimmed, prefix) {
				trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, prefix))
				hit = true
				break
			}
		}
		if !hit || len([]rune(trimmed)) < 4 {
			break
		}
	}
	title = trimmed
	// 去掉开头的【…】/［…］栏目前缀（财联社、证券时报的快讯常见格式）
	for {
		trimmed := strings.TrimSpace(title)
		runes := []rune(trimmed)
		if len(runes) < 4 {
			break
		}
		if runes[0] != '【' && runes[0] != '[' && runes[0] != '［' {
			break
		}
		closeIdx := -1
		for i := 1; i < len(runes); i++ {
			if runes[i] == '】' || runes[i] == '］' {
				closeIdx = i
				break
			}
		}
		if closeIdx < 0 && runes[0] == '[' {
			// 半角方括号配对的另一种写法
			for i := 1; i < len(runes); i++ {
				if runes[i] == ']' {
					closeIdx = i
					break
				}
			}
		}
		if closeIdx < 0 || closeIdx > 12 {
			break
		}
		title = strings.TrimSpace(string(runes[closeIdx+1:]))
	}
	runes := []rune(title)
	if len(runes) > eventTitleMaxRunes {
		return string(runes[:eventTitleMaxRunes-1]) + "…"
	}
	return title
}

// stripHeadlineStamp 去掉标题开头的快讯署名时间戳。
//
// 财联社等快讯的标题常写成「财联社11月12日电，<正文>」，这段署名既不是
// 标题内容，还会让所有快讯共用同一个开头，折叠时被误判成同一件事。
func stripHeadlineStamp(title string) string {
	runes := []rune(title)
	limit := 20
	if len(runes) < limit {
		limit = len(runes)
	}
	cut := -1
	for i := 0; i < limit; i++ {
		if runes[i] == '，' || runes[i] == ',' {
			cut = i
			break
		}
	}
	if cut <= 0 || cut > 16 {
		return title
	}
	segment := string(runes[:cut])
	// 只认「媒体名 + 时间戳」这种署名。「【快讯】央行降准…，机构看好…」的
	// 逗号只是正常断句，整段切掉会把标题主语切没。
	if !newsSourceRe.MatchString(segment) {
		return title
	}
	rest := strings.TrimSpace(string(runes[cut+1:]))
	if len([]rune(rest)) < 4 {
		return title
	}
	return rest
}

// calculateHotIndex 计算热度指数（1-100）
//
// 原来的权重（条数×10 + 来源×15 + 热度/10 + 关键词×5）在 10 条资讯时就顶到
// 100，TOP10 里每一行都是 100，指数等于没有。现在把每一项都做饱和封顶，
// 10~15 条的中等话题落在 50~70，只有真正铺开的大话题才会接近 100。
func (c *Clusterer) calculateHotIndex(news []*NewsItem, keywords []string, sourceCounts map[string]int) int {
	// 基础分：新闻数量（40 条封顶）
	baseScore := min(len(news)*4, 50)

	// 平台多样性加分
	platformScore := min(len(sourceCounts)*6, 24)

	// 热度加分
	hotScore := 0
	for _, item := range news {
		hotScore += item.HotScore
	}
	hotScore = min(hotScore/15, 16)

	// 关键词数量加分
	keywordScore := min(len(keywords), 10)

	total := baseScore + platformScore + hotScore + keywordScore
	return min(max(total, 1), 100)
}

// deduplicateEvents 去重事件
//
// 同一标题只保留一条：同名事件大多来自相邻时间桶对同一话题的重复发现，
// 保留热度更高的那个即可，避免 TOP10 里出现三条「ai openai」。
// 去重键是归一化标题而非全部关键词——关键词集合差一个尾词也不该算新事件。
func (c *Clusterer) deduplicateEvents(events []*HotEvent) []*HotEvent {
	byKey := make(map[string]*HotEvent, len(events))
	order := make([]string, 0, len(events))

	for _, event := range events {
		key := identityKeyOf(event.Keywords, event.Title)
		if existing, ok := byKey[key]; ok {
			if event.HotIndex > existing.HotIndex {
				*existing = *event
			}
			continue
		}
		byKey[key] = event
		order = append(order, key)
	}

	unique := make([]*HotEvent, 0, len(order))
	for _, key := range order {
		unique = append(unique, byKey[key])
	}
	return unique
}

// mergeOlder 把旧事件中的信息合并进新事件：补充新窗口里没扫到的新闻、
// 累计平台计数、并集相关股票，热度取两者较高值。
func (e *HotEvent) mergeOlder(older *HotEvent) {
	if older == nil {
		return
	}

	seen := make(map[string]bool, len(e.NewsItemIDs))
	for _, id := range e.NewsItemIDs {
		seen[id] = true
	}
	for _, id := range older.NewsItemIDs {
		if !seen[id] {
			e.NewsItemIDs = append(e.NewsItemIDs, id)
		}
	}

	for source, count := range older.SourceCounts {
		e.SourceCounts[source] += count
	}

	stockSet := make(map[string]bool, len(e.RelatedStocks))
	for _, code := range e.RelatedStocks {
		stockSet[code] = true
	}
	for _, code := range older.RelatedStocks {
		if !stockSet[code] {
			e.RelatedStocks = append(e.RelatedStocks, code)
		}
	}

	if older.HotIndex > e.HotIndex {
		e.HotIndex = older.HotIndex
	}
}

// eventSignature 生成事件签名（标题内容哈希，用作事件 ID）
//
// 签名只由标题决定：同一话题在不同时间桶里聚出的关键词尾集总有细微
// 差异，若把关键词拼进签名，标题相同的事件也会得到不同 ID，
// INSERT OR REPLACE 变成了纯 INSERT，同名事件就这样在库里越积越多。
func (c *Clusterer) eventSignature(identity string) string {
	sig := eventTitleKey(identity)
	return fmt.Sprintf("%x", sha256.Sum256([]byte(sig)))[:16]
}

// eventTitleKey 是文本的归一化键：小写、去首尾空白。
func eventTitleKey(title string) string {
	return strings.ToLower(strings.TrimSpace(title))
}

// identityKeyOf 是事件的身份键：取频次最高的两个关键词，排序后拼接。
//
// 为什么不用标题：标题现在是簇内代表新闻的原标题，同一话题在新窗口里换了
// 代表稿就会换标题，拿它当身份会让同一事件被拆成多条、ID 每次刷新都漂移。
// 关键词来自聚类本身，才是话题的内核。排序是为了让「ai etf」与「etf ai」
// 这类顺序差异不产生两条事件。
func identityKeyOf(keywords []string, fallbackTitle string) string {
	top := make([]string, 0, 2)
	seen := make(map[string]bool, 2)
	for _, kw := range keywords {
		kw = eventTitleKey(kw)
		if kw == "" || seen[kw] {
			continue
		}
		seen[kw] = true
		top = append(top, kw)
		if len(top) == 2 {
			break
		}
	}
	if len(top) == 0 {
		return eventTitleKey(fallbackTitle)
	}
	sort.Strings(top)
	return strings.Join(top, " ")
}

// DeduplicateNews 新闻去重
func (c *Clusterer) DeduplicateNews(news []*NewsItem) []*NewsItem {
	seen := make(map[string]bool)
	var unique []*NewsItem

	for _, item := range news {
		signature := c.newsSignature(item)
		if !seen[signature] {
			seen[signature] = true
			unique = append(unique, item)
		}
	}

	return unique
}

// newsSignature 生成新闻签名（用于去重）
func (c *Clusterer) newsSignature(item *NewsItem) string {
	// 使用标题和来源生成签名
	sig := string(item.Source) + "-" + item.Title
	return fmt.Sprintf("%x", sha256.Sum256([]byte(sig)))[:16]
}

// UpdateEventStatus 更新事件状态
func (c *Clusterer) UpdateEventStatus(ctx context.Context) error {
	if c.store == nil {
		return ErrStoreNotSet
	}

	now := time.Now()
	filter := HotEventFilter{
		Status: []EventStatus{EventStatusActive},
		Limit:  100,
	}

	result, err := c.store.GetHotEvents(ctx, filter)
	if err != nil {
		return err
	}

	for _, item := range result.Items {
		event, err := c.store.GetHotEventDetail(ctx, item.ID)
		if err != nil {
			continue
		}

		// 判断事件状态
		if now.Sub(event.UpdatedAt).Hours() > 24 {
			event.Status = EventStatusEnded
		} else if now.Sub(event.UpdatedAt).Hours() > 6 {
			event.Status = EventStatusCooling
		}

		if err := c.store.SaveHotEvent(ctx, event); err != nil {
			return err
		}
	}

	return nil
}

// EnsureHotEvents 保证「热点TOP10」有数据。
//
// 事件只由 RefreshEvents 生成；若从来没有刷新过（首次启动、老库升级），
// 列表页永远是空的。这里检查是否存在活跃事件，没有且库里有新闻时
// 先补一次刷新。带访问间隔限流：避免每次列表请求都触发一次全量聚类。
func (c *Clusterer) EnsureHotEvents(ctx context.Context) (int, error) {
	if c.store == nil {
		return 0, ErrStoreNotSet
	}
	if !c.ensureReady() {
		return 0, nil
	}
	return c.RefreshEvents(ctx)
}

// ensureReady 报告是否需要补建热点事件；通过时顺带记录本次时间。
func (c *Clusterer) ensureReady() bool {
	c.ensureMu.Lock()
	defer c.ensureMu.Unlock()

	if time.Since(c.lastEnsure) < ensureCooldown {
		return false
	}
	c.lastEnsure = time.Now()

	result, err := c.store.GetHotEvents(context.Background(), HotEventFilter{
		Status: []EventStatus{EventStatusActive, EventStatusCooling},
		Limit:  1,
	})
	if err != nil {
		return false
	}
	return len(result.Items) == 0
}

// min 返回最小值
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// max 返回最大值
func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
