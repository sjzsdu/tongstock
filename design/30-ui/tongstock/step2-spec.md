# 第 2 步 · 主路径重排：UI 规范

状态：draft　｜　更新时间：2026-12-10　｜　关联：step2-flow.md、ADR-0001

沿用 `design/00-context/design-system.md` 的主题 token；本步新增动作色与状态色 token（ADR-0001 已批准），不新增字体或间距体系。

## 1. 新增 token

| Token | 值 | 用途 |
|---|---|---|
| `--action-buy` | `#1677ff` | 买入标签实心背景，文字 `#fff` |
| `--action-watch` | `#f59e0b` | 观察标签描边与文字 |
| `--action-avoid` | `#94a3b8` | 回避标签描边与文字 |
| `--action-insufficient` | `#64748b` | 数据不足标签虚线描边与文字 |
| `--action-downgrade` | `#f59e0b` | 名额已满降级：实心浅底 + 信息图标 |
| `--status-ok` | `#22c55e` | 系统正常 / 数据新鲜 |
| `--status-attention` | `#f59e0b` | 需关注 / 数据滞后 |
| `--status-blocked` | `#ef4444` | 阻断 / 请求失败 |
| `--status-neutral` | `#94a3b8` | 无数据 / 已关闭 |

禁止把 `--price-up`（`#ef4444`）用作买入、卖出或错误标签色。危险操作只用 `danger` 按钮 + 确认框（第 1 步已实现）表达。

## 2. 首页组件规格

### 2.1 Hero

| 元素 | 规格 |
|---|---|
| 标题 | `h1`，24 / 600 |
| 描述 | 14 / `#9ca3af`，最多 2 行 |
| 搜索框 | 高 44，圆角 10，主色按钮 |
| 输入提示 | 搜索框下方 12 / `#64748b`，随输入变化（见 step2-flow.md 第 6 节） |
| AI 结果 | 折叠容器，收起时一行摘要 + 「展开」；展开后 Markdown 按现有 `.markdown-body` 样式 |

### 2.2 决策摘要 `DecisionSummary`

| 项 | 规格 |
|---|---|
| 容器 | 卡片，3 等分，每格 padding 14/20，1px 分割线 |
| 标签 | 12 / secondary |
| 数值 | 22 / 600，等宽数字 |
| 注释 | 11 / tertiary |
| 窄屏 | <768 改 2 列，最后一项占满整行 |

字段固定为：今日候选（只数 + 方法数）、需处理持仓（退出/减仓数）、数据日期（本地日线 + 冻结标记）。

### 2.3 候选行 `CandidateRow`

| 元素 | 规格 |
|---|---|
| 排名 | 22px 宽，12 / tertiary，等宽 |
| 名称 + 代码 | 14 / 600 + 12 等宽，代码可点击 |
| 动作标签 | 按第 1 节 token；「名额已满降级」带 `InfoCircleOutlined` |
| 评分 | 18 / 600，右对齐，等宽 |
| 解释 | 12 / secondary，**最多 2 行**，超出 `title` 全文 |
| 操作 | 「跟踪这只」文字按钮，携带 `run.id` + 候选信息 |

行最小高度 72px，hover 背景 +3% 白，150ms ease。

### 2.4 系统状态折叠

收起态一行：圆点状态色 + 「系统状态」+ 总体标签 + 4 个信号（label + value）。
展开态：数据范围与读模型时间，12 / secondary。
不得出现在首屏（1440×900）。

### 2.5 首次引导

仅 `localStorage['tongstock.onboarding.done'] !== '1'` 时渲染；放在系统状态之后；主按钮「一键走通」+ 次按钮「跳过引导」。跳过写入 localStorage，不再占位。

## 3. 今日候选页组件规格

### 3.1 顶部统计 `ResultStats`

| 项 | 规格 |
|---|---|
| 主区 | 3 项：买入 / 观察 / 名额已满降级 |
| 数值 | 20 / 600，等宽；买入用 `--action-buy`，观察与降级用 `--action-watch` |
| 运行详情 | `Collapse ghost`，标题「运行详情」，含候选总数 / 扫描股票 / 可用方法 / 快照 ID，12 / secondary |
| 窄屏 | 3 项改 3 列，数字 18 |

### 3.2 候选表

沿用现有表格，仅改两点：

- 「解释」列 `max-width: 320px`，两行截断，超出 Tooltip 全文。
- 「动作」列使用第 1 节 token；「名额已满 · 降级观察」与真观察不可同色同形。

`scroll.x = 980` 不变；<768 冻结代码列。

### 3.3 分组说明

原 2 段 Alert 文案合并为 1 行：「按方法分组：每个方法本次最多 N 只买入候选 · 共 M 只、来自 K 个方法」，放在统计条下方，12 / secondary。

## 4. 统一空态组件 `DecisionEmpty`

| 插槽 | 规格 |
|---|---|
| 容器 | 卡片，左边框 3px 原因色（同状态色），padding 16 |
| 图标 | 18px，原因色 |
| ① 为什么空 | 15 / 600 |
| ② 证据 | 14 / secondary，最多 3 行；可选「查看明细」链接 |
| ③ 下一步 | 1 主按钮 + 0–2 次按钮，高 32/36 |

原因色映射：`data_not_synced` → attention；`no_verified_methods` → attention；`selection_not_run` → attention；`no_candidates` → ok（合法结果用绿色，不是警告）；`has_candidates` → 不渲染。

错误态与 401 使用第 1 步已实现的 Alert / AccessTokenModal，不进入本组件。

## 5. 抽屉与弹层

保持 antd 默认，不另设时长。AI 研究结果的展开/收起用 150ms ease 高度过渡；`prefers-reduced-motion` 下直接切换（第 4 步统一补）。

## 6. 可访问性

| 项 | 规格 |
|---|---|
| 标题 | 每页一个 `h1`；候选页「今日候选股票」为 h1，分组卡标题为 h2 |
| 动作标签 | 颜色之外必须有文字；「名额已满降级」带图标 |
| 决策摘要 | 数值容器 `role="group"`，每项有可读标签 |
| 搜索提示 | `aria-live="polite"`，值变化时播报 |
| 折叠区 | 用 antd `Collapse`，键盘可达 |
| 解释截断 | `title` 属性提供全文，屏幕阅读器可读全 |
| 空态 | 原因标题为 `h2`，动作按钮有明确动词 |

## 7. 状态矩阵（第 1 步 + 第 2 步完成后）

| 页面 | 默认 | 空 | 错误 | 无权限 | 超长文本 | 窄屏 |
|---|---|---|---|---|---|---|
| 今日决策 | 摘要+候选首屏可见 | 统一空态替换候选区 | Alert + 重试（第 1 步） | 页内 Token 输入（第 1 步） | 解释两行截断 | 摘要 2 列 |
| 今日候选 | 3 统计 + 折叠详情 | 拦截原因 + 统一空态 | Alert + 重试 | 页内 Token 输入 | 解释两行 + Tooltip | 代码列冻结 |
| 持仓卖出 | 数量加权口径（第 1 步） | 统一空态 | 独立错误态（第 1 步） | 页内 Token 输入 | 名称省略 | 卡片自适应 |
| 个股详情 | 不变 | 统一空态 | 独立错误态 | 页内 Token 输入 | 不变 | 第 4 步 |

## 8. 验收对照

效果图层：`design/40-visual/tongstock/dashboard.html#ready`（首屏顺序）、`selection.html#ready`（3 统计 + 运行详情）、`selection.html#empty`（统一空态）、`dashboard.html#unauthorized`（401）、`portfolio.html#ready`（数量加权）。
