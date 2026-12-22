# 我的选股方法 · 页面重设计稿

> 交付给设计与编码 agent 的定稿文档。目标：把「我的选股方法」从一张 11 列的机器表格，改造成用户**看得懂、能创建、能救活、能与今日选股联动**的可信方法库。
>
> 文档含：现状诊断（含本机真实数据）→ 设计原则 → 信息架构 → 三个页面的逐块规格 → 文案规范 → 数据契约 → 文件级改动地图 → 验收标准 → 非目标。
>
> 状态：设计已定稿并**已实现**（P0 + P1 + P2 + 第 13 章的股票池绑定）。实现状态与两处偏离见文末第 12 章，股票池改造见第 13 章。

---

## 1. 背景与诊断

### 1.1 页面现状（代码位置）

「我的选股方法」= 路由 `/methods`，实现分两层：

| 层 | 文件 | 现状 |
|---|---|---|
| 读模型 | `internal/desktop/page_methods.go:48` `methodsPage()` | 自建 11 列表格读模型：名称/状态/验证结论/样本外交易/胜率/样本外收益/最大回撤/夏普/版本/健康分/更新时间 |
| 视图 | `internal/desktop/action_pages.go:337` `MethodsPage()` | 页头 +「新增方法」按钮 +「载入内置示例方法」卡片 +「筛选与操作」卡片 + 行内「方法详情」卡片 + 表格 + 新增弹窗 |

用户的四个抱怨，逐条对应到代码：

| 抱怨 | 代码事实 |
|---|---|
| 进入后一脸懵 | 页头只有一个标题，没有一句说明这页是干什么的；顶部第一个区块是「载入内置示例方法」这种系统动作，不是用户价值 |
| 新增方法直接输入 JSON 肯定不合适 | `action_pages.go:551` `FormDialog("新增方法")` 里只有一个 `ui.TextArea(candidateJSON)` +「填入示例模板」按钮 |
| 点一行弹方法详情不行，要有一个方法详情 | `action_pages.go:518` `ui.Show(chosen.Len()==1)` → 表格上方出现「方法详情」SectionCard，出现在列表**内部**，随选择跳变、无法刷新、无法分享 |
| 一批拒绝状态更懵逼 | 16 行同权重表格，状态列统一「已拒绝」，验证结论列统一「样本外夏普低于 0.5」 |

### 1.2 本机真实数据（2026-12-21 实测）

库里 `investment_method_registry` 共 **16 条，状态 100% 为 `rejected`**，原因 100% 是 `oos_sharpe_below_threshold`：

| 方法 | 样本外交易 | 样本外收益 | 夏普 | 验证股票池 | 载入时间 |
|---|---|---|---|---|---|
| ma_alignment 均线多头 | 1137 | -0.10% | -1.08 | 300 只 | 12-19 13:16 |
| macd_bull | 1082 | +0.44% | -0.60 | 300 只 | 12-19 13:16 |
| volume_breakout | 854 | +0.52% | -0.06 | 300 只 | 12-19 13:16 |
| rsi_oversold | 1009 | -0.11% | -0.20 | 300 只 | 12-19 13:16 |
| boll_lower_bounce | 62 | -0.19% | -0.78 | 300 只 | 12-19 13:16 |
| boll_strong_bounce | 18 | -0.78% | -1.95 | 300 只 | 12-19 13:16 |
| **custom 我的新高放量策略** | **14545** | **+0.53%** | **-0.03** | **5185 只** | **12-21 20:40** |

活表日线现状：`kline` 表 ktype=9 覆盖 **5225 只**、1990-01-19 → 2026-12-21。

### 1.3 根因结论（三条，缺一不可）

1. **不是门槛太严。** 样本外收益在 ±0.8% 以内、夏普大面积为负 —— 这些规则在 A 股日频上确实没有稳定正收益。调低门槛只会放行噪声，违反项目红线（绝不硬编码 `verified`）。**不改门槛数值。**
2. **15 条内置方法的证据是过时窄样本。** 2026-12-19 13:16 一次性载入时，活表里只有 300 只股票满足窗口内 ≥30 根日线；12-21 的自定义方法验证时股票池已是 5185 只。**同批种子今天重跑，结论可能不同 —— 这是可修的真实数据问题。**
3. **页面把「验证实验」当成了「我的方法」。** 用户看到的是"我的方法全是垃圾"，系统真实状态是"我还没有一个能用的方法"。这两句话必须分开表达。

连带影响：`internal/selection/engine.go:280` 只接受 `verified`/`observing`，因此**今日选股当前 eligible=0、选不出票**。

### 1.4 附带发现的技术债

- `methodregistry.EvidenceSummary`（`internal/methodregistry/types.go:27`）**没有保存 blocker 明细**，只有 `confidence_reason` 一个结论码。要在 UI 里说清"哪条门槛没过、实际值多少"，必须新增字段。
- 种子管线有幂等闸门（`internal/methodseed/service.go:169`）：同 family + 同 hash 已登记就跳过。**重跑内置种子必须先删旧记录**；而自动研究管线已正确处理（`internal/methodautomation/orchestrator.go:290` 只在证据可用时跳过）。

---

## 2. 目标、用户旅程与硬约束

### 2.1 三条用户旅程（设计的成功标准）

**旅程 A · 首次使用（3 分钟内）**
进入页面 → 一句话知道这页是干什么的 → 选一条创建路径（描述想法 / 模板改造 / 结构化向导）→ 得到一个"正在验证"的过程 → 看到结论和下一步。

**旅程 B · 日常查看（10 秒内）**
进入页面 → 立刻看到"哪几个方法在用、今天选出了什么" → 点进某个方法 → 看懂它的规则和证据 → 返回。

**旅程 C · 救活一个没通过的方法**
发现一个方法"未通过验证" → 打开详情 → 看到具体差在哪条门槛、实际值多少 → 按建议改一项 → 重跑验证 → 状态变化。

### 2.2 硬约束（不可违反）

| # | 约束 | 出处 |
|---|---|---|
| H1 | 绝不把未过门槛的方法显示为「已验证」；人工不能写 verified | `internal/methodregistry/policy.go` `Policy.Initial` |
| H2 | 只读活表真实全量数据，不冻结快照、不用 mock | `internal/methodseed/service.go` `resolveInput` |
| H3 | 未接通后端的动作不得显示为可用按钮 | 项目红线 |
| H4 | 缺失的指标显示「待验证」，不得显示 0 或 "—" 冒充 | `methodregistry/types.go` SharpeRatio 注释 |
| H5 | 所有数字带口径（分段均值 ≠ 累计收益） | `internal/validation/stats.go:161` |
| H6 | 数据陈旧/离线/证据不足必须诚实表达 | 项目 states 约定 |

---

## 3. 信息架构

```
/methods                         方法库（列表 + 摘要 + 分区）
/methods/{id}                    方法详情（独立页面，可刷新/可分享）
/methods/new                     新增方法向导（第 1 步落地为路由，进入向导后原地推进）
/research/{id}                   已有：AI 研究工作台详情（不变）
```

**导航归属**：`/methods/{id}` 的侧栏高亮仍落在「我的选股方法」（参照 `navPathFor` 对 `/research/{id}` 的处理，`internal/desktop/shell/routes.go:155`）。

**与选股的联动**（P2）：
- 方法库 → 「今天命中 N 只」→ 跳 `/selection?method={id}`
- 今日决策/信号筛选 → 「本次用了 M 个方法」→ 跳 `/methods/{id}`

---

## 4. 状态与文案规范

### 4.1 生命周期状态词表（替换现有标签）

| 内核状态 | 现有中文 | **新中文** | 语气 | 用户解读 |
|---|---|---|---|---|
| `verified` | 已验证 | **在用** | success | 通过验证，参与今日选股 |
| `observing` | 观察中 | **观察中** | info | 通过验证，前向表现待积累 |
| `degraded` | — | **已降级** | warn | 曾通过，前向表现变差 |
| `candidate` | — | **验证中** | info | 正在验证 |
| `draft` | 草稿 | **草稿** | muted | 还没验证过 |
| `rejected` | 已拒绝 | **未通过验证** | muted | 实验结论，不代表方法本身坏 |
| `retired` | — | **已停用** | muted | 手动停用，不参与选股 |

**关键改法**：`rejected` 不再叫"已拒绝"。拒绝的是**这次验证**，不是方法本身；并且默认不出现在列表主区。

### 4.2 验证结论文案（替换 `deskMethodConfidenceReason` 的单句输出）

现有：`"样本外夏普低于 0.5"` —— 说了结论没说差距。
**新**：列表用一句话，详情用门槛对照表。

| 原因码 | 列表一句话 | 详情对照行 |
|---|---|---|
| `insufficient_oos_trades` | 样本外交易不足 8 笔，样本太少 | 样本外交易 ≥ 8 笔 → 实际 6 笔 ✗ |
| `no_trades` | 回测没有产生交易 | 同上 + 触发原因提示 |
| `multiple_testing_not_significant` | 多个候选里挑出来的，统计上不显著 | 多重检验不显著 ✗ |
| `oos_sharpe_below_threshold` | 样本外夏普 0.28，低于 0.5 的门槛 | 样本外夏普 ≥ 0.50 → 实际 0.28 ✗ |
| `oos_max_drawdown_above_threshold` | 样本外最大回撤 45%，超过 40% 的门槛 | 最大回撤 ≤ 40% → 实际 45% ✗ |
| `hard_blocker:*` | 未过硬门槛：交易笔数不足 | 逐条列出 blocker |
| `soft_blocker:*` | 有软门槛未过，但已可进入观察 | 软门槛（不影响使用） |

### 4.3 门槛对照表的数据来源（设计要点）

| 门槛 | 阈值 | 来源 | 实际值来源 |
|---|---|---|---|
| 样本外交易笔数 | ≥ 8 | `internal/validation/critic.go:135` | `EvidenceSummary.OOSTrades` |
| 硬门槛交易笔数 | ≥ 10 | `internal/ai_critic/critic.go:81` | blocker 明细（需新增） |
| 样本量 | ≥ 30 | `internal/ai_critic/critic.go:80` | blocker 明细（需新增） |
| 样本外夏普 | ≥ 0.50 | `internal/validation/critic.go:148` | `EvidenceSummary.SharpeRatio` |
| 样本外最大回撤 | ≤ 40% | `internal/validation/critic.go:151` | `EvidenceSummary.OOSMaxDrawdown` |
| 成本占比 | ≤ 30% | `internal/ai_critic/critic.go:83` | blocker 明细（需新增） |
| 单票权重 | ≤ 15% | `internal/ai_critic/critic.go:85` | blocker 明细（需新增） |
| 集中度 | ≤ 50% | `internal/ai_critic/critic.go:86` | blocker 明细（需新增） |
| 超额收益 | ≥ 2% | `internal/ai_critic/critic.go:87` | blocker 明细（需新增） |
| 超额夏普 | ≥ 0.20 | `internal/ai_critic/critic.go:88` | blocker 明细（需新增） |
| 隔离期 / 清洗期 | ≥ 5 天 / ≥ 3 天 | `internal/ai_critic/critic.go:89` | blocker 明细（需新增） |
| 训练集占比 / 特征重叠 | ≥ 50% / ≤ 80% | `internal/ai_critic/critic.go:91` | blocker 明细（需新增） |

> **实现要求**：`methodregistry.EvidenceSummary` 需新增 `Blockers []GateBlocker`（code / severity / metric / threshold / evidence），由 `methodregistry.ValidationEvidence.RegistryEvidence()`（`policy.go:12`）从 `validation.EvidenceBundle.Blockers` 填入。
> 存储侧无需建表：`methodregistryrepo/sqlite.go:38` 存的是整个 `method_json`。**但旧记录没有该字段**，历史方法要看到完整对照表必须重跑验证 —— 这与 1.3 的第 2 点是同一件事。

---

## 5. 页面 A：我的选股方法（列表）

### 5.1 区块结构

```
┌────────────────────────────────────────────────────────────────────┐
│ 我的选股方法                                      [＋ 新增方法]     │
│ 方法 = 一套选股规则 + 一次真实回测的证据。只有「在用」和「观察中」   │
│ 的方法参与今天的选股。                                             │
├────────────────────────────────────────────────────────────────────┤
│ 3 个在用 · 1 个观察中 · 16 个未通过 · 数据日期 2026-12-21          │
│                              [重跑验证] [批量清理] [展开实验区]     │
├────────────────────────────────────────────────────────────────────┤
│ ▾ 我的方法（参与今日选股）                                         │
│  ┌────────────────────────────────────────────────────────────┐    │
│  │ 均线多头排列                              ● 在用            │    │
│  │ MA5>MA10>MA20 且收盘站上 MA20 时买入，跌破 MA10 卖出       │    │
│  │ 拿 3~20 日 · 止损 -7% · 全市场可用股                        │    │
│  │ 样本外 1137 笔 · 胜率 54.2% · 收益 +8.2% · 夏普 0.62      │    │
│  │ 健康 82 · 今天命中 3 只        [查看详情 →]                 │    │
│  └────────────────────────────────────────────────────────────┘    │
│                                                                    │
│ ▸ 实验与未通过（16）                                               │
│   多数未通过原因：样本外夏普低于 0.5 · 其中 15 个的证据仅覆盖 300 只  │
│   [重跑验证] [全部展开] [清理]                                     │
└────────────────────────────────────────────────────────────────────┘
```

### 5.2 方法卡字段规格

| 区块 | 字段 | 数据来源 | 缺失时 |
|---|---|---|---|
| 标题 | 名称 | `methodregistry.Card.Name` | — |
| 标题 | 状态徽章 | `Card.Status` → 4.1 词表 | — |
| 标题 | 家族 / 版本 | `Card.FamilyID` / `Card.MethodVersionID` | 折叠进"详情" |
| 摘要 | 一句话规则 | `Card.EntrySummary` + `Card.ExitSummary` 拼接 | 「规则未填写」 |
| 摘要 | 适用范围 | `Card.Scope`（股票池/板块/市值） | 「未限定」 |
| 摘要 | 持有与止损 | `Card.HoldingPeriod` + 编译产物的止损止盈 | 「未设置」 |
| 证据 | 样本外交易 / 胜率 / 收益 / 夏普 | `Card.Evidence` | 「待验证」 |
| 健康 | 健康分 / 漂移 / 衰减 | `Card.Health` | 「未跟踪」 |
| 联动 | 今天命中 N 只 | 选股引擎按方法反查 | 「今天未命中」 |
| 操作 | 查看详情 | 跳 `/methods/{id}` | — |

**排序**：默认按「在用 → 观察中 → 未通过」，组内按更新倒序。
**筛选**：状态下拉（用 4.1 词表）+ 名称/规则关键词搜索 + 「只看影响今日选股」开关。删掉现在的「最低健康分」文本框（自由输入数字难用），改为健康分区间双滑块或预设档（≥80 / ≥60 / 全部）。

### 5.3 空态与异常态（每种都要有明确下一步）

| 状态 | 标题 | 正文 | 下一步 |
|---|---|---|---|
| 库里 0 个方法 | 还没有你的选股方法 | 方法 = 一套规则 + 一次真实回测的证据。写清楚规则，系统会在真实全市场日线上验证它能不能用。 | 三个入口按钮：描述想法 / 从模板改 / 结构化向导 |
| 有方法但全部未通过 | 还没有方法通过验证 | 16 个实验都登记在库里，但没有一个通过机器验证门槛 —— 所以今天选不出票。 | [重跑验证]（用最新数据）[看门槛说明] |
| 离线 | 无法连接数据源 | 当前为离线模式，方法列表与验证都无法进行。 | 恢复连接后重试 |
| 数据陈旧 | 数据日期落后 N 天 | 验证与选股用的是 2026-12-15 的数据 | [同步数据] |
| 筛选后为空 | 没有符合条件的方法 | 当前筛选条件下没有方法 | [清除筛选] |

### 5.4 交互规则（替换现有多选删除）

- **单击行 → 跳 `/methods/{id}`**（不再弹行内卡片）。
- 批量操作放进「实验区」工具条：批量重跑验证、批量删除（带确认对话框，写明"删除后不可恢复，审计记录保留"）。
- 保留"按住 Cmd 多选"的能力，但多选只在实验区生效，且选中计数常驻工具条。

---

## 6. 页面 B：方法详情 `/methods/{id}`

### 6.1 区块结构

```
┌────────────────────────────────────────────────────────────────────┐
│ ← 我的选股方法   均线多头排列   ● 在用   家族 seed-ma_alignment    │
│                                     [编辑规则] [重跑验证] [删除]   │
├──────────────────────────────┬─────────────────────────────────────┤
│ 规则                         │ 证据（样本外）                     │
│ 入场  MA5>MA10>MA20 且收盘   │ 交易 1137 笔 · 胜率 54.2%          │
│       站上 MA20              │ 收益 +8.2% · 最大回撤 12.1%        │
│ 退出  跌破 MA10 离场         │ 夏普 0.62 · Sortino 0.91           │
│ 失效  无                     │ 验证窗 2023-01-01 ~ 2025-12-31    │
│ 仓位  10% 权益 · 最多 8 只   │ 股票池 5185 只                     │
│ 持有  3~20 日 · 止损 -7%     │ 基准 超额 +3.1% · 超额夏普 +0.24   │
│ [编辑 → 存为新版本]          ├─────────────────────────────────────┤
│                              │ 门槛对照                           │
│                              │ 样本外夏普 ≥ 0.50   实际 0.62  ✓    │
│                              │ 样本外交易 ≥ 8 笔   实际 1137 ✓    │
│                              │ 最大回撤 ≤ 40%      实际 12.1% ✓   │
│                              │ 成本占比 ≤ 30%      实际 6.2%  ✓   │
├──────────────────────────────┴─────────────────────────────────────┤
│ 版本时间线                                                            │
│  v2  2026-12-21  规则修改：持有期 3~20 日   → 未通过验证（夏普 0.28）│
│  v1  2026-12-19  首次登记                  → 未通过验证（夏普 -1.08）│
├────────────────────────────────────────────────────────────────────┤
│ 前向表现：健康 82 · 近 20 次前向样本 · 无漂移 · 无衰减                │
│ 今天选出了 3 只：600xxx、00xxxx、30xxxx   [看今日选股 →]            │
└────────────────────────────────────────────────────────────────────┘
```

### 6.2 区块规格

| 区块 | 内容 | 数据来源 | 备注 |
|---|---|---|---|
| 头部 | 名称、状态徽章、家族、版本、更新时间 | `Card` | 状态徽章用 4.1 词表 |
| 规则 | 人话入场/退出/失效 + 仓位 + 持有 | `Card.Rules`（EntryRule/ExitRule/InvalidRule/Position/Holding） | **人话优先**，机器 AST 折叠在"查看编译产物"里 |
| 证据 | 样本外指标 + 验证窗 + 股票池 + 基准 | `Card.Evidence` | 每个数字带口径脚注：收益为分段均值 |
| 门槛对照 | 见 4.3 | 新增 `Blockers` + `EvidenceSummary` | 未通过项标红并给建议 |
| 建议 | 针对未过门槛的 1~3 条可执行建议 | 由 `methods` 编译器与验证 bundle 生成 | 例：夏普不足 → "放宽持有期至 20 日再试" |
| 版本时间线 | 每次版本 + 当时的验证结论 | `Method.Versions` + `Registry.Audit` | 审计事件用中文动作名 |
| 前向表现 | 健康分、样本数、漂移/衰减/执行偏差 | `Card.Health` | 空 → "尚未积累前向样本" |
| 今日命中 | 今天该方法选出的票 | 选股引擎反查（P2） | 无 → "今天未命中" |

### 6.3 详情页的动作

| 动作 | 行为 | 后端 |
|---|---|---|
| 编辑规则 | 打开向导第 3~5 步（规则/仓位/持有），保存为**新版本**并自动重跑验证 | `UpdateMethodRules` |
| 重跑验证 | 用当前活表数据重跑，产出新版本证据 | `RevalidateMethod` |
| 删除 | 确认后删除，审计保留 | `DeleteMethod`（已有） |
| 停用 / 启用 | 只影响是否参与选股，不删记录 | 新增 `SetMethodActive` |

> **重跑验证的幂等**：不能直接复用 `methodseed` 的跳过闸门（同 hash 会跳过）。需仿照 `methodautomation/orchestrator.go:290` 的判定：**仅当已有证据 passable 时才跳过**，否则重跑并追加版本。

---

## 7. 页面 C：新增方法向导

### 7.1 四个入口（JSON 降级）

| 入口 | 用户看到 | 背后 | 所需能力 |
|---|---|---|---|
| **A 描述你的想法** | 一个输入框："用一句话说清你的选股逻辑" | 复用 `internal/methodresearch` + `internal/adapter/methodresearchai`（名称/URL/文本三入口，AI 检索来源 → 还原规则 → 编译 → 验证队列） | 需配置模型；未配置时给"去配置"引导 |
| **B 从模板改** | 15 个内置种子 + 你自己的方法，点一个 → 进向导第 3 步 | `methods.SeedCandidates()` + `Card.Rules` 反解成向导字段 | 反解要覆盖 AST（见 7.4 限制） |
| **C 结构化向导** | 6 步表单 | `methods.Compile` | 主力路径，必须完整可用 |
| **D 高级：导入 JSON** | 折叠在底部，带 schema 校验和逐字段报错 | `methods.Candidate` | 给开发者/迁移用 |

### 7.2 六步向导（路径 C）

| 步 | 标题 | 字段 | 控件 | 校验 |
|---|---|---|---|---|
| 1 | 起名与说明 | 名称、一句话说明 | 单行输入 / 多行输入 | 名称必填、≤40 字 |
| 2 | 适用范围 | 股票池、板块、市值区间、户均持股区间、平均换手率、是否排除 ST、市场状态、最大持仓数 | 下拉 + 数值区间 + 多选 | 股票池必选；市值上下限需有序 |
| 3 | 什么时候买 | 入场条件（条件行，可 AND/OR 组合） | 条件行编辑器：指标下拉 + 比较符 + 右值（常量/另一指标） | 至少 1 条；指标必须在内建目录内；**前视检查** |
| 4 | 什么时候卖 | 出场条件、失效条件 | 同上 + 可留空 | 可空 |
| 5 | 买多少、拿多久 | 仓位模式与比例、最大持仓数、最短/最长持有日、止损、止盈、移动止盈 | 下拉 + 数值 | 仓位 0~1；止损为负；持有期 min ≤ max |
| 6 | 怎么算成功 | 持有期（验证标签）、目标收益、价格基准、成功条件 | 下拉 + 数值 | 用于判定 outcome |
| → | 编译检查 | 诊断结果 | 实时回显 | 见 7.3 |
| → | 开始验证 | 全池真实日线回测 | 进度 + 阶段 | 见 7.3 |
| → | 结论 | 通过 → 进方法库；未通过 → 原因 + 建议 + 存为草稿 | 卡片 | — |

**指标下拉目录**（来自 `internal/methods/indicators.go`，只列真实支持的）：
价格量能 `open/high/low/close/volume/amount`；
均线 `ma{n}/ema{n}`；动量 `rsi{n}/macd_dif/macd_dea/macd_hist/kdj_k/kdj_d/kdj_j/bias{n}/ret{n}/return1/updays{n}/upstreak`；
通道 `boll_mid/boll_upper/boll_lower`；波动 `volatility{n}/atr{n}/atrp{n}/amplitude{n}`；
量价 `volma{n}/volratio{n}/obv{n}/amihud{n}`；
位置 `closepos/upshadow/downshadow/gap_pct/offhigh{n}/offlow{n}/prevhigh{n}/prevlow{n}/cci{n}/willr{n}`。

**比较符**：`gt / lt / eq / gte / lte`（`internal/methods/types.go` `CmpOp`）。
**可组合节点**：`and / or / not / in_window / rank / cross`。

### 7.3 编译检查与验证流水线

**编译检查（保存前，实时）**
- 指标名是否受支持 → 错误："指标 `foo` 不受支持，可选：…"
- 是否含未来函数（用到当日不可得的数据）→ 错误
- 条件是否为空、参数是否缺失 → 错误
- 歧义条件 → **警告并要求确认**，不允许静默猜测（`methods.Compile` 的 `ambiguous` 节点语义）

**验证流水线（点"开始验证"后）**
阶段文案（真实进度，不假装）：① 编译规则 ② 解析真实股票池 ③ 冻结验证窗口 ④ 全池回测 ⑤ 样本外统计 ⑥ 门槛判定 ⑦ 注册结果。
每阶段显示真实耗时与股票数；失败时显示失败阶段与真实错误。

**结论页**
- 通过：直接出现在列表「我的方法」区，并说明"从今天起参与选股"。
- 未通过：显示门槛对照表（哪条差多少）+ 建议 + 两个动作：**改规则再试**（回到向导第 3 步）/ **存为草稿**（留在实验区）。

### 7.4 向导字段 ↔ `methods.Candidate` 映射

| 向导字段 | Candidate 字段 | 类型 |
|---|---|---|
| 名称 | `name` | string |
| 说明 | `description` | string |
| 来源类型 | `source_kind` | structured / natural_lang / existing_paradigm |
| 股票池 | `universe` | string |
| 板块 | `board_filter` | []string |
| 市值区间 | `market_cap_min/max` | *float64 |
| 户均持股区间 | `avg_shares_per_holder_min/max` | *float64 |
| 平均换手率区间 | `avg_turnover_min/max` | *float64 |
| 排除 ST | `exclude_st` | bool |
| 市场状态 | `market_state` | []string |
| 最大持仓数 | `max_positions` | int |
| 特征依赖 | `feature_deps` | []string（由向导自动推导） |
| 入场/出场/失效 | `entry_rule/exit_rule/invalid_rule` | *Expr |
| 仓位 | `position_mode/position_pct/position_lots` | string/*float64/*int |
| 持有 | `holding_min_days/holding_max_days` | int |
| 止损/止盈/移动止盈 | `stop_loss_pct/take_profit_pct/trailing_stop_pct` | *float64 |
| 验证标签 | `outcome`（horizon_days/target_return_pct/price_basis/success） | OutcomeRule |

**限制（必须在向导里如实说明）**
- 反解（路径 B）只支持 `indicator / constant / compare / and / or` 子集；遇到 `rank / cross / in_window` 的模板，在向导里显示"此模板含横截面/交叉规则，请用 JSON 导入或 AI 研究路径"，**不做静默降级**。
- 路径 A（描述想法）依赖已配置的模型；未配置时按钮禁用并给"去配置"入口（`research_page.go` 已有 `configGateCard` 可复用）。

---

## 8. 数据契约

### 8.1 读模型（新增 `internal/desktop/method_view.go`）

```go
// MethodSummary 是列表卡片的一条数据。
type MethodSummary struct {
    ID          string
    Name        string
    FamilyID    string
    VariantID   string
    VersionID   string
    Status      string            // 内核状态
    StatusLabel string            // 4.1 词表
    StatusTone  string
    RuleLine    string            // 一句话规则
    EntrySummary string
    ExitSummary  string
    HoldingPeriod string
    UniverseLabel string
    Evidence    MethodEvidenceView
    Health      *methodregistry.HealthState
    HitsToday   int
    UpdatedAt   string
}

// MethodEvidenceView 是证据块：数值都带口径，缺失即 nil。
type MethodEvidenceView struct {
    OOSTrades    int
    WinRate      *float64
    Return       float64
    MaxDrawdown  float64
    Sharpe       *float64
    Sortino      *float64
    UniverseSize int
    WindowStart  string
    WindowEnd    string
    Confidence   string
    Reason       string
    Gates        []GateResult   // 门槛对照
}

// GateResult 是一条门槛判定。
type GateResult struct {
    Name      string
    Threshold string
    Actual    string
    Passed    bool
    Severity  string   // hard / soft / info
    Advice    string
}

// MethodDetail 是详情页数据 = 摘要 + 规则 + 版本 + 审计 + 今日命中。
type MethodDetail struct {
    MethodSummary
    Rules         *methodregistry.CardRules
    Scope         methods.Scope
    Invalidations []string
    Versions      []MethodVersionView
    Audit         []methodregistry.AuditEvent
    TodayHits     []SelectionHit
}
```

**复用原则**：全部由 `methodregistry.Card`（`internal/methodregistry/types.go:161`）与 `Registry.Audit` 组装，**页面层不自己从 `Method` 拼字段**（现有 `page_methods.go` 自己拼了 11 列，是重复实现）。

### 8.2 服务方法（Facade 新增）

```go
MethodCards(ctx) ([]MethodSummary, error)                 // 列表两个分区
MethodDetail(ctx, id) (*MethodDetail, error)              // 详情
RevalidateMethod(ctx, id) (<-chan SyncProgress, error)    // 重跑验证（追加版本）
CreateMethod(ctx, draft MethodDraft) (<-chan SyncProgress, error)  // 编译+回测+注册
UpdateMethodRules(ctx, id, draft) (<-chan SyncProgress, error)    // 改规则→新版本→重验
ValidateDraft(draft MethodDraft) (MethodDraftDiagnostics, error)  // 编译检查，不写库
```

`MethodDraft` 用结构体承载向导字段（不用 map），由 `DraftToCandidate(draft) (*methods.Candidate, error)` 转换（新增于 `internal/methods/`）。

### 8.3 领域层改动

| 改动 | 文件 | 说明 |
|---|---|---|
| `EvidenceSummary` 新增 `Blockers []GateBlocker` | `internal/methodregistry/types.go` | 从 bundle.Blockers 填，policy.go 的 `RegistryEvidence()` 里补 |
| `GateBlocker` 结构 | 同上 | code/severity/metric/threshold/evidence |
| 门槛对照生成器 | 新增 `internal/methodregistry/gates.go` | 由 EvidenceSummary + Blockers 生成 `[]GateResult`，纯函数、可单测 |
| 建议生成器 | 新增 `internal/methodregistry/advice.go` | 由未过门槛产出 1~3 条可执行建议 |
| 重跑幂等判定 | 新增/修改 | 仿 `methodautomation/orchestrator.go:290`，仅证据 passable 时跳过 |
| 指标目录导出 | `internal/methods/indicators.go` | 导出 `BuiltinIndicators() []IndicatorDoc`，供向导下拉；编译检查共用同一目录 |

### 8.4 读模型迁移

现有 `PageData`（`internal/desktop/page_types.go:53`）是"表格行"模型，撑不起卡片式列表 + 分区 + 详情。
**方案**：`/methods` 不再走 `PageData`，改为专用读模型（8.1）。其他页面继续用 `PageData`，不做全局改造。

---

## 9. 文件级改动地图

### P0 · 先修数据与页面骨架（让"在用区"能出现东西）

| 文件 | 改动 |
|---|---|
| `internal/methodregistry/types.go` | `EvidenceSummary` 加 `Blockers`；新增 `GateBlocker` |
| `internal/methodregistry/policy.go` | `RegistryEvidence()` 填入 blocker 明细 |
| `internal/methodregistry/gates.go`（新） | 门槛对照生成器 + 建议生成器 |
| `internal/methodregistry/registry.go` | `Revalidate` 相关方法（追加版本 + 重算状态） |
| `internal/desktop/method_view.go`（新） | 读模型 `MethodSummary/MethodDetail/GateResult` |
| `internal/desktop/facade_methods.go`（新） | `MethodCards/MethodDetail/RevalidateMethod` |
| `internal/desktop/page_methods.go` | `methodsPage()` 改为分区读模型；不再自建 11 列 |
| `internal/desktop/action_pages.go` | `MethodsPage()` 改为卡片式；新增方法详情页挂载；删除行内详情卡与 JSON 弹窗 |
| `internal/desktop/shell/routes.go` | 新增 `RouteMethodDetail = "/methods/{id}"`；routeTitles、navPathFor、routeTitle 同步 |
| `internal/desktop/shell/shell.go` | 路由 switch 增加 `case r.Match(RouteMethodDetail)` |
| `internal/desktop/desk_labels.go` | 状态词表（4.1）+ 门槛文案（4.2/4.3） |
| `internal/methodseed/service.go` | 重跑路径：证据 passable 才跳过（非 passable 必须重验） |

**P0 还包含一次真实数据动作**：删掉 15 条 `seed-*` 旧记录（审计保留），用当前 5225 只全池数据重跑内置种子，让证据不再停留在 300 只窄样本上。

### P1 · 新增方法向导

| 文件 | 改动 |
|---|---|
| `internal/methods/draft.go`（新） | `Draft` 结构、`DraftToCandidate()` |
| `internal/methods/indicators.go` | 导出 `BuiltinIndicators()` 目录 |
| `internal/desktop/method_wizard.go`（新） | 六步向导 UI、条件行编辑器、诊断实时回显、验证进度 |
| `internal/desktop/facade_methods.go` | `ValidateDraft/CreateMethod/UpdateMethodRules` |
| `internal/desktop/action_pages.go` | 「新增方法」按钮 → 向导第一步；JSON 折叠进「高级」 |

### P2 · 联动与治理

| 文件 | 改动 |
|---|---|
| `internal/selection` | 按方法反查今日候选，供卡片"今天命中 N 只" |
| `internal/desktop/action_pages.go` | 今日决策/信号筛选页显示"本次用了哪些方法" |
| `internal/methodregistry` | `SetMethodActive`（停用/启用） |
| `internal/desktop/action_pages.go` | 「数据更新后自动重验」开关（写入设置页） |

### 测试要求（随代码一起交付）

- `internal/desktop/page_methods_test.go`：分区、摘要、空态文案
- `internal/desktop/action_pages_test.go`：向导 6 步、诊断回显、JSON 高级入口存在
- `internal/methodregistry/gates_test.go`：门槛对照生成、建议文案
- `internal/methodseed`：非 passable 证据不被幂等跳过
- `internal/desktop/page_routes_test.go`：`/methods/{id}` 路由可达且高亮归属正确

---

## 10. 验收标准

| # | 标准 | 怎么测 |
|---|---|---|
| A1 | 首次进入 0 个方法时，页面给出定位说明 + 三个创建入口，**看不到 JSON 输入框** | 手工 + 快照测试 |
| A2 | 新增一个方法全程不需要输入 JSON；向导 6 步可在 2 分钟内完成 | 手工计时 |
| A3 | 「在用」「观察中」方法出现在列表第一屏；「未通过验证」默认折叠，折叠头显示数量与首要原因 | 截图测试 |
| A4 | 每个未通过的方法，在详情页能看到"哪条门槛没过 + 实际值 + 门槛值" | 单测 gates_test + 截图 |
| A5 | 方法详情有独立 URL `/methods/{id}`，刷新后仍在，可从列表行单击进入 | 路由测试 |
| A6 | 列表卡片能回答三问：什么时候买/卖、现在能不能用、今天选出了什么 | 走查 |
| A7 | 缺失指标显示「待验证」，缺货/离线/数据陈旧各有明确文案与下一步 | 状态测试 |
| A8 | 重跑验证能产出新版本并重算状态，不被幂等闸门挡住 | 单测 |
| A9 | 页面不出现编造数据；所有按钮都接真实后端 | 走查 + 按钮盘点 |
| A10 | 验证门槛数值未被改动 | diff 审查 `ai_critic` / `critic.go` |

---

## 11. 非目标（本次不做）

- 不改验证门槛数值，不放宽夏普/回撤/成本阈值（H1）
- 不让人工或 AI 直接写 `verified`
- 不做方法市场、评分排行、策略分享社区
- 不做多账户、权限、协作
- 不做 `/methods` 之外页面的读模型迁移（其他页继续用 `PageData`）
- 不做方法历史行情回放图表（可作为 P3 独立提案）

---

## 附录 A：现状代码索引

| 关注点 | 位置 |
|---|---|
| 读模型（要改） | `internal/desktop/page_methods.go:34`（列）、`:48`（methodsPage） |
| 页面（要改） | `internal/desktop/action_pages.go:337`（MethodsPage）、`:551`（新增弹窗）、`:518`（行内详情卡） |
| 状态/文案 | `internal/desktop/desk_labels.go:289`（状态）、`:299`（结论文案） |
| 生命周期与状态机 | `internal/methodregistry/policy.go`、`registry.go:135`（删除） |
| 方法卡数据 | `internal/methodregistry/types.go:161`（Card）、`:27`（EvidenceSummary） |
| 编译器与规则模型 | `internal/methods/compiler.go:16`（Candidate）、`types.go`（Expr/Scope）、`indicators.go` |
| 验证与门槛 | `internal/validation/critic.go:127`（ExplainConfidence）、`internal/ai_critic/critic.go:78`（默认门槛） |
| 种子载入与幂等 | `internal/methodseed/service.go:169` |
| 选股资格判定 | `internal/selection/engine.go:280` |
| 路由与侧栏 | `internal/desktop/shell/routes.go:16`（RouteMethods）、`:155`（navPathFor）、`shell.go:419` |
| 已有详情页先例 | `internal/desktop/research_page.go:42`（`/research/{id}`） |
| AI 研究管线（路径 A 复用） | `internal/methodresearch`、`internal/adapter/methodresearchai` |

## 附录 B：本设计引用的真实数据快照

来源：`~/.tongstock/cache/tongstock.db`，读取时间 2026-12-21 23:3x。

- `investment_method_registry`：16 行，status 全部 `rejected`
- 证据：`json_extract(method_json,'$.versions[0].evidence.*')`，confidence_reason 全部 `oos_sharpe_below_threshold`
- `kline`（ktype=9）：5225 只，19901219–20261221

---

## 12. 实现状态（2026-12-21）

### 12.1 已交付

| 阶段 | 状态 | 关键落点 |
|---|---|---|
| P0 领域层 | 完成 | `methodregistry/{policy,registry,gates,advice}.go`、`methodseed/service.go`、`selection/{types,engine}.go` |
| P1 领域层 | 完成 | `methods/{draft,indicators}.go` |
| P0 桌面层 | 完成 | `desktop/{method_view,facade_methods,method_page,method_detail_page}.go`、`shell/routes.go`、`desk_labels.go` |
| P1 桌面层 | 完成 | `desktop/method_wizard.go`（6 步向导） |
| P2 联动 | 完成 | `desktop/selection_methods.go`：选股页与今日决策页的「本次用了哪些方法」，方法名点开即进 `/methods/{id}` |
| P2 治理 | 完成 | `methodregistry.Policy.Restore` + `Registry.SetMethodActive`（详情页「停用/启用」）、`config.SyncConfig.AutoRevalidateMethods`（设置页开关 + 全市场同步后自动重验） |

### 12.2 与设计稿的两处偏离（都是加法，不是减法）

1. **不删旧记录，改为在同一个方法上追加版本。** 设计稿第 8 章写的「删掉 15 条 `seed-*` 旧记录 + 重跑」，实现上改成「用当前全池数据重跑，落在同一个方法上追加一个新版本」。理由：重跑的 family 与 variant 不变，注册会落到同一个方法 ID 上，旧版本留在版本时间线里，证据链可追溯；删除反而丢历史。状态由 `policy.Initial` 按新证据重算，红线不变。
2. **幂等闸门给「重跑验证」让路。** `methodseed.Options` 新增 `ForceRevalidate`（显式重验不再被「同内容已登记」跳过）与 `OnlyCandidates`（只验指定候选，不顺手重跑 15 个内置种子）；新增 `Revalidations`，让批量重验时每个方法落回它自己的 family。选股运行新增 `eligible_method_ids`，让「本次用了哪些方法」可核对。

### 12.3 验收标准对照

| # | 状态 | 说明 |
|---|---|---|
| A1 | 通过 | 空库时给出定位说明与三个创建入口，JSON 只在向导最后一步的高级入口里 |
| A2 | 通过 | 6 步向导全程不写 JSON |
| A3 | 通过 | 活跃卡片在上，实验区折叠，折叠头带数量与首要原因 |
| A4 | 通过 | `methodregistry.Gates` 逐条门槛对照（门槛值 + 实际值 + 是否已知） |
| A5 | 通过 | `/methods/{id}` 独立路由，可刷新、可分享、可从列表进入 |
| A6 | 通过 | 卡片回答「买什么/卖什么」「现在能不能用」「今天选出了什么」 |
| A7 | 通过 | 缺失指标显示「待验证」；缺货/离线/陈旧各有文案 |
| A8 | 通过 | `ForceRevalidate` 让重跑验证真的重跑并追加版本（见 12.2） |
| A9 | 通过 | 页面不编造数据；未接通后端的按钮不显示 |
| A10 | 通过 | 验证门槛数值未改动（`validation/critic.go`、`ai_critic/critic.go` 未动） |

---

## 13. 股票池绑定（2026-12-21 追加）

### 13.1 为什么要改

用户原话：**「每一个方法都要对应一个适当的股票池，而不是全部的股票池；当然不指定股票池时，使用的是默认的股票池。」**

改之前，「股票池」这个字段在四个环节上都没有真正生效：

| 环节 | 改前的实际行为 | 问题 |
|---|---|---|
| 方法库存 | 15 个内置种子全部标 `universe_usable` | 所有方法一个池，池成了装饰 |
| 验证 | `methodseed` 整批共用一个池（活表全市场 5185 只） | 证据是「全市场口径」，方法的适用对象没有被表达 |
| 选股 | `internal/selection/scope.go` 明写 fail-open，池标签被忽略 | 池不参与选股，方法和整个市场仍然绑死 |
| 向导 | 下拉里给 `universe_csi300` / `csi800` / `csi1000` | 本地没有成分股数据，是假标签 |

结论：池必须从「一个字段」变成「方法契约的一部分」——验证在它上面回测，选股在它里面选，不声明就用默认池。

### 13.2 池目录

`internal/universe` 是池目录（领域层）：一个池就是一组可机器判定的条件 + 一个中文名。

| 池 ID | 中文名 | 成分口径 | 本机解析只数（2026-12-22） |
|---|---|---|---|
| `universe_usable` | 全市场可交易 | 沪深主板 + 创业板 + 科创板 + 北交所，去除 ST / 停牌 / 退市 / 上市不满 60 天 | 5221 |
| `universe_main` | 沪深主板 | 60 / 00 开头，叠加可交易过滤 | 3194 |
| `universe_gem` | 创业板 | 300 / 301 开头，叠加可交易过滤 | 1410 |
| `universe_star` | 科创板 | 688 开头，叠加可交易过滤 | 617 |
| `universe_beijing` | 北交所 | 8 / 4 开头，叠加可交易过滤 | 0 |
| `pool:<股票池ID>` | 用户自建池 | 池里的自定义条件 + 停牌 / 退市 / 上市天数过滤 | 取决于池 |

- **默认池** = `universe_usable`，设置页可改（配置项 `universe.default_pool`）；方法不声明池时用它。
- **北交所池如实是 0 只**：本机 `stockinfo` 里没有 8 / 4 开头的代码（5221 只股票 = 1493 只 0 开头主板 + 1410 只创业板 + 2318 只 6 开头），页面显示 0 而不是编一只出来。
- **不做市值分层池**：方法的 scope 已经有市值下限 / 上限，再加一层市值池就是同一件事两个入口。
- **删掉 `universe_csi300` / `csi800` / `csi1000`**：本地没有成分股数据，留着就是骗人。

### 13.3 两个环节都生效

| 环节 | 实现 | 口径 |
|---|---|---|
| 验证 | `methodseed.resolveSeedUniverse` | 方法的池在验证窗口结束日按 PIT 口径解析，与「日线根数够长」的股票取交集；证据里的 `universe_size` 就是实际参与验证的股票数 |
| 选股 | `selection.resolveMethodPool` | 池 ∩ 当天快照；池外不逐只记排除，记一条方法级排除 `method_universe_pool`（含池外数量）；池与快照交集为空 → `method_universe_empty` |

三条兜底口径（宁可少限制，也不假装能选）：

1. **方法没声明池** → 不限制，整个快照宇宙参与，与从前一致。
2. **声明的池不在目录里**（老的、只带标签的方法）→ 同样不限制：不能因为一个看不懂的标签就选不出票；页面把它标成「未知池」。
3. **池解析失败** → 报错，不静默降级成全市场。

**池进内容哈希** ⇒ 改池等于新变体（新方法），不是新版本 ⇒ 旧的 15 条 `seed-*` 方法行必须作废（审计保留），否则同一个方法会同时存在两套口径的证据。

### 13.4 时点安全

| 属性 | 能否进历史回测 | 理由 |
|---|---|---|
| 板块 / 代码前缀 | ✅ | 由代码决定，一辈子不变 |
| 交易所 | ✅ | 同上 |
| ST / 停牌 / 退市 / 上市天数 | ✅ | 证券状态而非行情数值，按交易日用状态历史重建 |
| 市值 / 价格 / 换手率 / 涨跌幅 / 量比 | ❌ | 只有当天的值；拿今天看到的行情去筛昨天买什么，就是未来函数 |

自建池在历史回测里只允许 `exchange` / `board` / `excludeST` 三个字段（`universerepo.pitSafeFields`），其余字段直接跳过——宁可少一个条件，也不能让未来数据混进回测。

**已知边界**：自建池的 `excludeST` 取 `stockinfo.st_flag` 的当前值，不是状态历史（活表状态历史不全时以现值为准），所以自建池的 ST 排除在历史回测里略偏保守；内置池的 ST / 停牌 / 退市 / 上市天数是按交易日重建的，没有这个问题。

### 13.5 数据动作与真实结果

**数据动作**：先删掉 15 条旧 `seed-*` 方法行（审计保留，理由：内置种子重新分配股票池），再按新池重跑全部 15 个种子。

| 方法 | 股票池 | 参与验证股票数 | 样本外交易 | 夏普 | 状态 |
|---|---|---|---|---|---|
| ma_alignment 均线多头 | 沪深主板 | 3164 | 10961 | -0.769 | rejected |
| macd_bull MACD 多头 | 沪深主板 | 3164 | 10320 | -0.113 | rejected |
| trend_pullback 趋势回踩 | 沪深主板 | 3164 | 12202 | -0.536 | rejected |
| low_vol_uptrend 低波动趋势 | 沪深主板 | 3164 | 7520 | 0.131 | rejected |
| kdj_low_uptrend KDJ 低位承接 | 沪深主板 | 3164 | 3893 | -0.915 | rejected |
| vol_dryup_pullback 缩量回踩 | 沪深主板 | 3164 | 4654 | -0.146 | rejected |
| volume_breakout 量价突破 | 创业板 | 1402 | 4350 | 0.001 | rejected |
| gap_up_strength 跳空强势 | 创业板 | 1402 | 3821 | -1.236 | rejected |
| rsi_oversold 超卖反转 | 全市场可交易 | 5185 | 17781 | -0.141 | rejected |
| rsi6_extreme_reversal 短周期极端超卖 | 全市场可交易 | 5185 | 11447 | -0.210 | rejected |
| boll_lower_bounce 布林下轨承接 | 全市场可交易 | 5185 | 1029 | -0.849 | rejected |
| boll_strong_bounce 下轨强承接 | 全市场可交易 | 5185 | 351 | -1.260 | rejected |
| kdj_extreme_bounce 极端超卖承接 | 全市场可交易 | 5185 | 375 | -1.090 | rejected |
| bias20_reversal 乖离超跌反转 | 全市场可交易 | 5185 | 2828 | 0.460 | rejected |
| bias20_deep_reversal 极端超跌反转 | 全市场可交易 | 5185 | 538 | -0.215 | rejected |

池的分配理由（写在 `internal/methods/seed.go` 的注释里）：

- **趋势与承接类**（均线多头、MACD 多头、趋势回踩、低波动趋势、缩量回踩、KDJ 低位承接）→ 沪深主板：靠的是稳定的趋势结构，主板标的结构最完整。
- **高弹性动量类**（量价突破、跳空强势）→ 创业板：这类信号主要出现在高弹性板块。
- **反转与错杀类**（RSI 超卖 / 极端超卖、乖离超跌 / 极端超跌、KDJ 极端超卖、布林下轨承接 / 强承接）→ 全市场可交易：错杀在各个板块都发生，限定板块反而把样本削没。

**诚实结论**：验证门槛数值一个字没改（`internal/validation/critic.go`、`internal/ai_critic/critic.go` 未动），所以 eligible 仍然是 0，今天仍然选不出票。最接近通过的是 `bias20_reversal`：夏普 0.46（门槛 0.50）、样本外 2828 笔。池绑定解决的是「方法适用于谁」，不能让一个没有样本外优势的规则变成能用的方法——选不出票是诚实结果，不是 bug。

### 13.6 改动地图

| 文件 | 改动 |
|---|---|
| `internal/universe/universe.go`（新） | 池目录：`Catalog` / `Default` / `ByID` / `IsKnown` / `CustomPoolID` / `Label` / `BoardOf`；默认池 `universe_usable` |
| `internal/universe/resolver.go`（新） | `Resolver` 接口：`Resolve(ctx, poolID, date, pitSafe)` |
| `internal/adapter/universerepo/resolver.go`（新） | 内置池走 `SQLiteUniverseProvider.BuildUniverse`（按交易日重建）；自建池走 `stockpoolrepo.FilterInfos` + 可交易过滤；`pitSafeFields` 白名单 |
| `internal/methodseed/service.go` | `Deps.Pools`、`Options.OnlyCandidates/ForceRevalidate/Revalidations`、`resolveSeedUniverse`、`poolIDOf`；`Outcome` 增加 `Universe/UniverseSize/Note` |
| `internal/selection/universe.go`（新）+ `engine.go` | `Engine.SetPools`、`resolveMethodPool`；池限定扫描；`method_universe_pool` / `method_universe_empty` 排除 |
| `internal/methods/seed.go` | 15 个种子按适配的池分配（带中文理由注释） |
| `internal/desktop/method_view.go` | 卡片显示适用股票池；`MethodPoolOption`；`methodPoolPicker` 行式池选择器（mygo 的 Select 无法动态替换 options，故用可点击行） |
| `internal/desktop/facade_methods.go` | `MethodPoolService`、`MethodPools`、`DefaultMethodPool`、`poolSize`、`latestTradeDate` |
| `internal/desktop/method_wizard.go` | 向导第 2 步选池（真实池列表 + 默认池） |
| `internal/desktop/settings_page.go` + `page_settings.go` | 设置页默认股票池选择 + 配置读写 |
| `pkg/config/config.go` | `UniverseConfig{DefaultPool}` 与配置项 `universe.default_pool` |
| `internal/desktop/facade.go`、`facade_decision.go`、`internal/background/background.go`、`cmd/cli/method_seed_commands.go`、`cmd/cli/selection_commands.go` | 接线：注入池解析器、`engine.SetPools`、CLI 侧 `Pools` / `SetPools` |

### 13.7 遗留与边界

- 自建池的 `excludeST` 用当前 `st_flag`（非状态历史），历史回测里偏保守（见 13.4）。
- 北交所池在本机是空池（`stockinfo` 没有北交所代码）。
- 池成分按交易日重建，但方法验证用的是**验证窗口结束日**那一天的池成分；历史某一天的池成分没有单独回放。
- 用户自建的方法（`seed-custom-我的新高放量策略`）仍声明 `universe_usable`：用户的方法不自动改口径，改池要用户自己在向导里选。

