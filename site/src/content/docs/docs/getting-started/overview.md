---
title: 概览
description: TongStock 解决什么问题、由哪几层组成、以及为什么“空榜单”是正常结果。
---

TongStock 围绕两个问题组织产品：**今天买什么**，以及**持仓什么时候卖**。

它不是一个“把行情数据摆出来让你自己看”的工具。数据只是原料，产品的输出是**带证据的决策**：候选股、买入窗口、仓位上限、退出计划，以及每条结论背后的方法、样本与验证口径。反过来，当验证通不过门槛时，它会明确地什么都不推荐。

## 三层结构

| 层 | 职责 | 代码位置 |
| --- | --- | --- |
| AI 层 | 对话、页面解读、方法研究与 F10 美化：把自然语言研究问题转成结构化候选，或把页面上的数字讲清楚 | `internal/agents`、`internal/agentservice`、`internal/methodresearch`、`internal/aisession` |
| 确定性引擎 | 编译、哈希版本化、冻结快照、回测、证据审查、每日选股、卖出判断 | `internal/methods`、`internal/selection`、`internal/backtest`、`internal/paradigms`、`internal/positiondecision` |
| 交易与复盘 | 真实成交账本、模拟炒股、每日复盘的前向跟踪 | `internal/trading`、`internal/simtrading`、`internal/dailyreview` |
| 数据层 | TDX 协议接入、本地 SQLite、DB-first 读取与同步水位 | `pkg/tdx`、`pkg/storage`、`internal/app/stockdata` |
| 内核与多端 | 共享装配内核、后台任务、CLI 与 MyGo 原生桌面端 | `internal/core`、`internal/background`、`internal/desktop`、`cmd/` |

关键分工是：**AI 不直接产生买卖建议**。它产出的是可被确定性代码编译和验证的候选；能不能进入“今日决策”，取决于验证结果。

## 三种使用方式

1. **MyGo 桌面端** —— 单窗口原生应用，左侧栏按五组排开 17 个入口：今日（首页、今日决策、每日复盘）、行情（自选股、股票池、个股浏览历史、板块、新闻热点）、选股（我的选股方法、信号筛选、AI 研究工作台、AI 助手）、交易（持仓卖出、模拟炒股）、系统（证券主数据、质量与验收、配置）。「市场快照」不是侧栏入口：它是排查快照的页面，从「质量与验收」进入。个股详情是搜索或列表进入的路由页。无 webview、不监听端口。每一页的用法见[桌面端](/docs/desktop/overview/)。
2. **CLI** —— `quote`、`indicator`、`screen`、`block`、`watchlist`、`sim` 等查询与交易命令，加上 `discover`、`method`、`validate`、`market`、`select`、`position`、`automation` 完整的决策流水线。
3. **AI 助手（Skills）** —— `npx skills add sjzsdu/tongstock` 后，在支持 Skills 的助手里直接用自然语言调用 CLI。

桌面端自己还有两条 AI 路径：**AI 解读**把正在显示的页面交给模型解释（只读，不挂工具），**AI 助手**则用软件本身的功能替你做事（加入自选、创建股票池、记录复盘等，破坏性操作先问你）。两者都走同一套 OpenAI-compatible 适配层，配置见[系统：数据、验收与配置](/docs/desktop/system/#agent)。

三种方式进程内共用同一个 DB-first 数据服务与 `internal/core` 内核：先查本地 SQLite 与同步水位，数据缺失或过期时只从 TDX 同步缺失部分，再回读数据库。桌面端与 CLI 同时运行时通过文件锁串行化写操作。

## 为什么会出现空榜单

这是设计意图，不是故障。每次选股都要求方法在**真实、已冻结**的数据上通过验证；不满足就返回空列表，并说明被排除的原因（数据不足、证据等级不够、样本没通过门槛等）。系统宁可今天不推荐，也不会用今天的市值回填历史、不会把停牌当成没成交、不会把推断出来的持仓血缘伪装成原始方法。

## 下一步

- [安装](/docs/getting-started/install/) 并跑起来
- [首次运行与配置](/docs/getting-started/first-run/) 了解 `~/.tongstock/` 里都有什么
- [三步上手](/docs/getting-started/three-steps/) 走一遍主流程
