# TongStock 设计系统与约束

本文件记录 **代码中实际存在** 的视觉与交互约束。凡标注「事实」的条目均可追溯到源码；凡标注「未定义」的条目表示代码里没有统一来源，属于待补齐项。

基准：`web/`（React 19 + antd 6.3.7 + Tailwind 4），深色单主题。

---

## 1. 颜色

### 1.1 主题色（唯一来源）

来源：`web/src/theme/appTheme.ts:10-40`，`algorithm: theme.darkAlgorithm`。

| Token | 值 | 用途 |
|---|---|---|
| `colorPrimary` | `#1677ff` | 主按钮、选中菜单、链接强调 |
| `colorSuccess` | `#22c55e` | 成功语义 |
| `colorError` | `#ef4444` | 错误语义 |
| `colorWarning` | `#f59e0b` | 警告语义 |
| `colorBgBase` | `#0b1220` | 页面底色 |
| `colorBgContainer` | `#111827` | 卡片、浮层 |
| `colorBorder` | `#1f2937` | 分割线、描边 |
| `borderRadius` | `10` | 全局圆角 |
| Layout `siderBg` / `bodyBg` / `headerBg` | `#0f172a` / `#0b1220` / `#0b1220` | 外壳 |
| Menu `darkItemSelectedBg` / `darkItemHoverBg` | `#1677ff` / `#1e293b` | 菜单态 |

### 1.2 行情色（语义唯一来源）

来源：`web/src/lib/palette.ts:1-12`。A 股惯例：涨红跌绿。

| Token | 值 | 说明 |
|---|---|---|
| `up` | `#ef4444` | 上涨 |
| `down` | `#22c55e` | 下跌 |
| `flat` | `#cbd5e1` | 平盘 |
| `avg` | `#facc15` | 分时均价线 |
| `prevClose` | `#f59e0b` | 昨收虚线 |

CSS 侧通过 `main.tsx:22-24` 注入 `--price-up` / `--price-down` / `--price-flat`，`index.css:136-146` 的 `.price-up/.price-down/.price-neutral` 引用同一来源。**这是全站唯一做到 TS/CSS 单一来源的色板。**

### 1.3 组件内硬编码色（未收敛）

事实：`web/src` 中 `#52c41a` / `#ff4d4f` / `#faad14` 共出现 17 处，与主题的 `#22c55e` / `#ef4444` / `#f59e0b` 并行存在，形成两套语义相近但色值不同的成功/错误/警告色。

| 场景 | 色值 | 位置 |
|---|---|---|
| 系统信号灯 ok / attention / blocked | `#52c41a` / `#faad14` / `#ff4d4f` | `web/src/components/dashboard/SystemHealthPanel.tsx:5-9` |
| 空榜原因图标色 | `#52c41a` / `#faad14` / `#1677ff` | `web/src/components/dashboard/EmptyStatePanel.tsx:14-20` |
| 引导步骤状态图标 | `#52c41a` / `#8c8c8c` / `#faad14` / `#ff4d4f` | `web/src/components/dashboard/OnboardingWizard.tsx:16-21` |
| 运行日志数值色 | `#1677ff` / `#52c41a` / `#faad14` | `web/src/components/dashboard/WorkLogPanel.tsx:6-10` |
| 选股统计数字 | `#cf1322` / `#d46b08` / `#ad6800` | `web/src/pages/SelectionResult.tsx:532-537` |
| 涨跌统计 | `#ef4444` / `#22c55e` | `web/src/pages/Portfolio.tsx:136-143` |

结论：颜色有 3 层来源（主题 token、行情色板、组件字面量），且第 3 层混用 antd 预设色与主题色。

### 1.4 颜色语义冲突（事实）

同一个红色同时承担 4 种含义：

| 含义 | 示例 | 位置 |
|---|---|---|
| 上涨 | 统计「总盈亏」正值 | `web/src/pages/Portfolio.tsx:136` |
| 买入 | 候选动作标签 `buy` | `web/src/pages/SelectionResult.tsx:43` |
| 卖出/危险 | 「卖出」按钮 `danger` | `web/src/pages/Portfolio.tsx:191-193` |
| 错误/阻断 | 系统状态 `blocked`、`Alert type="error"` | `SystemHealthPanel.tsx:9` |

在「买入红、卖出也红」的页面里，红色不指示方向，只指示「与钱有关」。详见 `design/60-decisions/ADR-0001-semantic-color-layer.md`。

### 1.5 新增动作色与状态色（ADR-0001 已批准，第 2 步落地）

| Token | 值 | 用途 |
|---|---|---|
| `--action-buy` | `#1677ff` | 买入标签实心，文字 `#fff` |
| `--action-watch` | `#f59e0b` | 观察标签描边 |
| `--action-avoid` | `#94a3b8` | 回避标签描边 |
| `--action-insufficient` | `#64748b` | 数据不足虚线描边 |
| `--action-downgrade` | `#f59e0b` | 名额已满降级，带信息图标 |
| `--status-ok` | `#22c55e` | 正常 / 新鲜 |
| `--status-attention` | `#f59e0b` | 关注 / 滞后 |
| `--status-blocked` | `#ef4444` | 阻断 / 失败 |
| `--status-neutral` | `#94a3b8` | 无数据 / 关闭 |

规则：`--price-up` 只用于涨跌与盈亏；危险操作靠按钮形态 + 确认框，不用红色标签表达。

---

## 2. 字体与字阶

### 2.1 字体族

事实：`web/src/index.css:10-15`

```
font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif;
```

未定义中文回退字体（无 `PingFang SC` / `Microsoft YaHei` / `Noto Sans SC`），实际依赖系统默认中文映射。

### 2.2 字阶（未定义）

事实：主题未设置 `fontSize` 系列 token，字号散落在内联 `style` 与 CSS 中，共 **17 种**取值：

| 字号 | 出现次数 | 典型用途 |
|---|---|---|
| 9 | 2 | 徽标数字 |
| 10 | 2 | 极次要标注 |
| 11 | 23 | 侧栏副标题、方法 ID、辅助说明 |
| 12 | 125 | 次级正文、说明文字（事实上的小字基准） |
| 13 | 8 | 聊天正文、Markdown 正文（`index.css:236`） |
| 14 | 3 | antd 默认正文 |
| 15 | 1 | 空态标题 |
| 16 | 8 | 卡片标题、侧栏品牌 |
| 18 | 2 | 空态图标 |
| 20 | 2 | 统计数字 |
| 22 | 1 | 运行日志数值 |
| 24 | 1 | antd Statistic |
| 28 | 3 | 页面标题 |
| 32 | 2 | 情绪百分比 |
| 34 | 2 | 大号数据 |
| 36 | 1 | 大号数据 |
| 48 | 2 | 空态图标 |

结论：没有 4/8 步进的字阶；12px 与 13px 两个「小字」并存，同一层级文字在不同页面差 1px。正文基准在 antd 组件、Markdown、Tailwind 三处分别为 14 / 13 / 16。

### 2.3 标题层级（事实）

| 页面 | 主标题组件 | 层级 |
|---|---|---|
| 今日决策 | `Title level={2}` | h2 |
| 持仓卖出 | `Title level={3}` | h3 |
| 今日候选股票 | `Title level={3}` | h3 |
| 个股详情 | 无页面标题，只有 `StockInfoHeader` | — |

全站没有任何页面渲染 `h1`（`web/src/pages` 下无 `level={1}`）。

---

## 3. 间距

**未定义间距 token。** 事实：

- 卡片内边距由 `Card.bodyPadding: 20` 统一（`appTheme.ts:36-38`）。
- 页面主容器：`Content` padding `24`（桌面）/ `12`（<768px）（`web/src/App.tsx:298`）。
- 纵向分块间距：`Space size={20}`（今日决策）、`size={16}`（持仓、今日候选）、`size={12}`（分组卡片）。
- 栅格间距：`Row gutter={[16, 16]}`。
- 常用内联值：6 / 8 / 10 / 12 / 14 / 16 / 24 / 32。

结论：实际存在 4 的倍数倾向，但没有声明基准（4px 或 8px），`10`/`14` 这类非标值混入。

## 4. 圆角与阴影

| 项 | 值 | 来源 |
|---|---|---|
| 全局圆角 | 10 | `appTheme.ts:17` |
| 搜索框 | 8 | `index.css:118` |
| 聊天气泡按钮 | 6 | `index.css:403` |
| 徽标 | 6 | `index.css:555` |
| 胶囊按钮 | 999 | `index.css:431` |
| 卡片阴影 | `0 10px 30px rgba(0,0,0,0.18)` | `index.css:83-85` |
| 浮动按钮阴影 | `0 6px 16px rgba(0,0,0,0.35)` | `index.css:433` |

圆角有 5 档（6/8/10/999 + 主题 10），未说明层级规则。

## 5. 层级（z-index）

**未定义分层 token。** 事实值：

| 值 | 用途 | 来源 |
|---|---|---|
| 1000 | 个股 K 线全屏 | `StockDetail.tsx:119` |
| 2000 | 换股进度条 | `index.css:156` |
| 2 | 聊天「回到底部」 | `index.css:434` |

全屏层（1000）低于进度条（2000），意味着全屏 K 线时进度条仍会覆盖在其上。

## 6. 动效

| 动效 | 触发 | 时长 / 缓动 | 位置 |
|---|---|---|---|
| 列表行 hover 背景 | hover | 150ms ease | `index.css:383,458,460,538` |
| 会话项 hover | hover | 150ms ease | `index.css:383` |
| 复制按钮淡入 | hover / focus-visible | 150ms ease | `index.css:398` |
| 输入框描边 | focus | 200ms | `index.css:449` |
| 换股进度条 | 数据刷新中 | 1200ms linear **infinite** | `index.css:158-168` |

**未实现 `prefers-reduced-motion`**：全仓 grep 无匹配。`revalidate-slide` 是无限循环动画，属于 WCAG 2.2.2（Pause, Stop, Hide）需要提供关闭手段的类型。

## 7. 断点

| 断点 | 判定方式 | 行为 |
|---|---|---|
| < 768px | JS `window.innerWidth` | 侧栏隐藏，改抽屉；Header 换行；内容 padding 12 |
| < 360px | JS `window.innerWidth` | 搜索框折叠为图标，点开独占一行 |
| ≥ 992px | CSS media query | 资讯侧栏吸顶；情绪数字改容器查询单位 |
| xs/sm/md/lg | antd 栅格 | 卡片列数 |

结论：断点来源有 3 套（JS 视口判断、CSS media query、antd 栅格），阈值 768 / 992 / antd 575/767/991 并不对齐。360px 以下无专门布局，仅折叠搜索。

## 8. 组件清单

事实：无自建组件库，全部基于 antd 6.3.7，包装组件集中在 `web/src/components/`。

| 组件 | 职责 | 位置 |
|---|---|---|
| `AppLayout` | 侧栏 + Header + 面包屑 + 移动抽屉 | `App.tsx:162-327` |
| `PageLoading` | 页面级加载（居中，`role="status"`） | `components/PageLoading.tsx` |
| `ErrorBoundary` | 渲染异常兜底，区分 chunk 失效 | `components/ErrorBoundary.tsx` |
| `EmptyStatePanel` | 首页空态分诊 + 下一步动作 | `components/dashboard/EmptyStatePanel.tsx` |
| `SystemHealthPanel` | 四路信号灯 | `components/dashboard/SystemHealthPanel.tsx` |
| `WorkLogPanel` | 运行现场统计 | `components/dashboard/WorkLogPanel.tsx` |
| `OnboardingWizard` | 四步引导 | `components/dashboard/OnboardingWizard.tsx` |
| `CandidateExplanation` | 候选列表 + 详情抽屉 | `components/dashboard/CandidateExplanation.tsx` |
| `StockSearchInput` | 全局搜索（代码/名称/拼音） | `components/StockSearchInput.tsx` |
| `SortHeader` / `VirtualResultTable` | 表格排序与虚拟滚动 | `components/` |

**缺失**：没有 `Stat`、`Empty`、`Alert` 的封装层，导致同一语义在 4 个页面用 4 种写法（见 `design/30-ui/tongstock/spec.md` 第 6 节）。

## 9. antd 6 API 混用（事实）

依赖为 antd `^6.3.7`（`web/package.json`），v6 已把若干 v5 属性改名，仓库内新旧写法并存：

| 属性 | 新写法 | 旧写法出现数 | 新写法出现数 |
|---|---|---|---|
| `Space` 方向 | `orientation` | 130 | 31 |
| `Card` 边框 | `variant="borderless"` | 8（`bordered={false}`） | — |
| `Card` 内边距 | `styles={{ body }}` | 7（`bodyStyle`） | 部分 |
| `Alert` 标题 | `title` | — | 与 `message` 并存 |

同一页面内也会切换，例如 `SelectionResult.tsx:503` 用 `title`，`Dashboard.tsx:365` 用 `message`。

## 10. 已有界面基准

事实：`site/public/shots/stock-detail.jpg`（官网使用）、`docs/` 与 `site/src/content/docs/docs/usage/web-ui.md` 描述页面职责。

未提供：任何 Figma / Sketch 源文件、组件规范文档、历史设计评审记录。

---

## 11. 待补齐清单

| 缺口 | 影响 | 状态 |
|---|---|---|
| 间距 token | 页面留白靠个案决定 | 未定义 |
| 字阶 token | 17 种字号，层级不稳定 | 未定义 |
| z-index 分层 | 全屏视图被进度条覆盖 | 未定义 |
| 状态色与行情色分离 | 红色四义 | ADR-0001 已批准，第 2 步落地 |
| `prefers-reduced-motion` | 无限动画不可关闭 | 未实现 |
| 中文回退字体 | 跨平台字重/字宽漂移 | 未定义 |
| 暗色单一主题 | 强光环境可用性 | 未定义（多数财经工具需要浅色） |
