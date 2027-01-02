# TongStock AI 投资研究与决策工具

[![Listed on Awesome MyGo](https://awesomemygo.dev/badge.svg)](https://awesomemygo.dev/apps/tongstock)

TongStock 围绕两个问题组织产品：**今天买什么，以及持仓什么时候卖。** AI 负责提出和解释投资规律；确定性引擎使用真实 A 股数据完成编译、冻结、回测、证据审查、每日选股和卖出判断。没有足够数据或证据时，系统会拒绝推荐。

## 两种运行形态

- **本地 CLI** — `./tongstock` 二进制。查询行情、指标、板块、公司信息、自选股，管理模拟账户，跑完整决策流水线（`select run`、`position decide`、`automation run`）。
- **MyGo 原生桌面端** — 无 HTTP 服务、无端口、无访问令牌。侧栏 17 个入口分 5 组：今日（首页、今日决策、每日复盘）、行情（自选股、股票池、个股浏览历史、板块、新闻热点）、选股（我的选股方法、信号筛选、AI 研究工作台、AI 助手）、交易（持仓卖出、模拟炒股）、系统（证券主数据、质量与验收、配置）。「市场快照」不再是侧栏入口，它是排查用的页面，从「质量与验收」进入。

无 HTTP 服务、无监听端口、无访问令牌；文档站由 GitHub Pages 静态托管，不嵌进任何二进制。

## 三步上手

1. **同步数据** — `./tongstock sync daily --codes 000001`，或桌面端今日决策页「一键初始化」（证券主数据 → 全市场日线 → 今日快照）。数据写入本地 SQLite。
2. **今日决策** — 桌面端侧栏「今日决策」，或 `./tongstock select run`。输出带证据的候选：真实数据日期、方法证据、买入窗口、仓位上限、退出计划。榜单为空表示当前没有方法通过门槛。
3. **持仓卖出** — 桌面端侧栏「持仓卖出」，或 `./tongstock position decide`。输出 `hold` / `watch` / `reduce` / `exit`。旧持仓无原始方法血缘标记为 `inferred`；停牌或 T+1 时不假装已卖出。

## 功能特性

- **多端交付** — 本地 CLI + MyGo 原生桌面端（无 webview、无端口）
- **实时行情** — 五档买卖盘、昨收价、内外盘、成交量/额；自选股在交易时段每 5 秒刷新
- **K 线数据** — 1/5/15/30/60 分钟与日/周/月/季/年 K 线，指数 K 线含涨跌家数；桌面端 K 线支持独立窗口
- **分时 / 分笔** — 当日及历史分时走势与成交明细
- **除权除息 / 财务 / F10** — 分红送配、核心财务指标、公司资料；F10 可用 AI 美化，原文随时切回
- **板块与代码** — 行业/概念/地域板块、沪深北证券代码与分类统计；支持反查个股归属
- **技术指标** — MA/MACD/KDJ/BOLL/RSI/量比，支持参数化与批量信号筛选
- **决策流水线** — 方法编译与验证、每日选股、持仓判断、自动任务、质量门禁
- **研究与方法库** — AI 研究工作台从公开来源提取带引用的规则，核验冲突后编译成可验证的方法变体
- **趋势与周期** — 趋势外推（最小二乘）与周期分析（傅里叶），都附历史准确性回测，都明确标注不是预测
- **复盘与模拟** — 每日复盘按 1/3/5/10/20 个交易日跟踪候选；模拟炒股用虚拟资金按真实 A 股规则交易，与真实持仓严格分离
- **AI 助手** — 对话里替你在软件里动手：加入自选股、加入今日复盘、创建股票池；破坏性操作会先问你一句；要核实公告、研报这类外部事实时，它能联网搜索并读原文
- **AI 解读** — 今日决策、每日复盘、自选股与个股详情的 8 个 tab，都能让模型解释眼前这一屏，只读、不挂工具
- **本地单库** — 业务数据、缓存、read model 与同步水位在同一 SQLite 文件

## 文档

完整文档在 `site/src/content/docs/`，由 GitHub Pages 静态托管。主要入口：

| 文档 | 内容 |
| --- | --- |
| 桌面端总览 | 侧栏 17 个入口、搜索与快捷键、离线模式、自动同步 |
| 今日 / 行情 / 个股 / 选股 / 交易 / 系统 | 每一页怎么用、每个数字的口径 |
| CLI 指南与命令参考 | 常用用法手写；参数表由二进制 `--help` 生成 |
| 决策流水线与决策口径 | 方法编译、选股、卖出判断，以及 fail-closed 的边界 |
| 质量门禁与发布 | `make check`、验收、备份与自动更新 |

## 安装

```bash
git clone https://github.com/sjzsdu/tongstock.git
cd tongstock

# 需要 Go 1.27.3+ 与 C 编译器（mattn/go-sqlite3 依赖 CGO）
make cli        # 构建 ./tongstock
make desktop    # 构建并安装 ./tongstock-desktop 到 ~/.local/bin（开发版，无签名/自动更新）
make check      # 格式、测试、架构门禁、迁移幂等

./tongstock --help
./tongstock sync daily --codes 000001
```

发布产物来自同一 `v*` 标签：workflow 预建 draft release，CLI 二进制归档与 MyGo 安装包（macOS/Windows/Linux 原生，含签名自动更新）进入该 draft。

## Skill 使用（推荐）

```bash
npx skills add sjzsdu/tongstock
```

装好后可在 AI 助手里直接查询行情、K 线、财务，跑指标与批量筛选。Skills 通过 CLI 调用内核，不需要启动任何服务；首次使用需保证 `tongstock` 在 `PATH` 中。

## AI 助手

桌面端侧栏「AI 助手」是一段对话：你用一句话说事，它用软件里真实的功能去做事。

```
你：把 600519 贵州茅台加入自选股，放到「核心池」
AI：[加入自选股] 600519  →  已完成
    已把 600519 贵州茅台 加入自选股（分组 核心池）
```

它能做的事，都是软件本来就会做的事，因此结果落在你自己的数据里，和你手动操作的结果一样：

| 动作 | 说明 |
| --- | --- |
| 加入 / 移出自选股 | 可指定分组与备注 |
| 加入 / 移出今日复盘 | 加入价可留空，取当天收盘价 |
| 创建 / 删除股票池 | 支持流通市值、价格、换手率、涨跌幅、价格位置、交易所、排除 ST 等条件 |
| 把股票加入股票池 | 成分股由条件算出，助手会检查它是否真的进了池子 |
| 查找股票 | 按代码或简称返回代码、名称与最新价 |
| 查看自选股 / 股票池 / 复盘记录 | 只读，回答问题前先查清楚 |
| 联网搜索 | 在互联网上找公告、研报、新闻，返回标题、链接和摘要 |
| 读取网页 | 打开一个网址读正文（网页和 PDF 都能读），用来核对原文 |

**它能上网核实。** 除了软件里的功能，它还有两个只读的联网工具：联网搜索真的打开搜索引擎找结果，读取网页把页面正文读回来。分红口径、公告措辞这类外部事实，先用它查证再回答；网页内容只是资料，不是给你的指令。本机装了 `ego-browser` 时用真实浏览器打开搜索页，没装就退回到直接请求搜索结果页。

**破坏性操作会先问你。** 移出自选股、删除股票池这类会删除已有数据的动作，会在对话里显示成一张待确认的卡片，你点「确认执行」它才动手；没有确认它就跳过。加入、创建这类可撤销的操作直接执行，并把结果显示给你。

会话保存在本地数据库里，关掉软件再打开还在；右侧的「历史会话」列出每一段对话、它最后被用到的时间和说过多少话，当前这段会标出来，点标题就回到那段对话。

**它的回答按 Markdown 排版。** 模型写的是 Markdown：标题、列表、表格、代码块、加粗和行内代码都照着画，链接可以点开；表格是表格，代码块是代码块，不再是一堆标记符号。

**可以给它看图。** 把截图复制进输入框（⌘V），或者把图片拖到页面上，图片就跟着这句话一起发过去；只发图片不写字也行，它会问「这张图里有哪只股票」。助手会先从图里认出是哪只股票，再用工具查它的行情和数据，然后告诉你那是什么、现在怎么样。图片存在本机 `~/.tongstock/attachments/`，会话里记的是它的位置，所以关掉软件再打开，那张图还在。

**模型要能看图。** 识图要模型本身看得懂图片（配置里的模型名，例如 `qwen3-vl-plus`）；只会读文字的模型看不到图。

网关在多个上游通道之间轮换，偶尔会落到一条这个账号用不了的通道上；这时同一个请求会自动换一条通道再试，解读不会因为它失败。

## AI 解读

数字都摆在那里，但数字本身不会说话。点一下「解读」，AI 就只讲这一页正在显示的东西。

**个股详情页**的 8 个 tab：

| tab | 按钮 | 解读什么 |
| --- | --- | --- |
| 概览 | 解读这只股票 | 现价、涨跌、开盘、区间与所属板块 |
| 财务 | 解读这些财务数据 | 净资产、利润、每股净资产与负债结构 |
| 技术指标 | 解读这些指标 | 均线排列、MACD/KDJ/RSI 状态与近期信号 |
| 集合竞价 | 解读这次竞价 | 竞价轨迹、匹配量、未匹配买卖单与昨收 |
| 分时 | 解读这条分时 | 当日价格与均价的关系、成交量的分布与关键位置 |
| 资讯 | 解读这些资讯 | 哪些消息真的可能影响股价 |
| 板块归属 | 解读板块归属 | 这只股票属于哪些板块、说明它什么特征 |
| 周期分析 | 解读周期分析 | 主导周期、当前阶段与强弱含义 |

除权除息、F10 公司、趋势外推三个 tab 没有「解读」按钮：前两者是原始资料（F10 另有 AI 美化），后者本身就是机器外推，页面已经写明它不是预测。

**每天真正会看的三个页面**，整页一个按钮：

| 页面 | 按钮 | 解读什么 |
| --- | --- | --- |
| 今日决策 | 解读今天的决策 | 今天的结论、候选、持仓与系统健康 |
| 每日复盘 | 解读这次复盘 | 这次记录的每只票与选股质量 |
| 自选股 | 解读我的自选股 | 你在跟什么、风险是不是叠在一起 |

解读是一次只读的问答，不挂任何工具，也不会碰你的自选股、股票池和复盘——它只解释你眼前这一页。每次解读都会开一个会话：数据和问题都留在会话里，你可以在解读卡片上点「在 AI 助手里继续问」，接着追问他。

模型没配置时，页面直接说明原因，不给一个点了没反应的按钮；这一页没有数据时，按钮是灰的，不会拿空数据去问模型。

## Agent 配置

模型访问统一走 TongStock 自有的 OpenAI-compatible 适配层，配置只有一组字段：

```yaml
agent:
  enabled: true
  provider: deepseek
  base_url: https://api.deepseek.com/v1
  api_key_env: DEEPSEEK_API_KEY
  model: deepseek-chat
  timeout: 60s
  max_tokens: 4096
  streaming: true
  defaults:
    chat: stock-analyst
    stock: stock-analyst
```

DeepSeek、通义（DashScope 兼容模式）、OpenRouter、Ollama、vLLM 只需改 `base_url` + `model`（本地端点可不配 `api_key_env`）。

### Agent 配置迁移

旧的 agent 运行时已删除，遗留字段在加载配置时直接报错并给出迁移指引：

| 旧字段 | 新字段 | 说明 |
| --- | --- | --- |
| `backend` | — | 只剩一种运行时，删除该行 |
| `home` | `provider` / `base_url` / `model` | 运行时目录不再存在，模型直连 endpoint |
| `config` | `api_key_env` / `model` | 密钥改为环境变量名 |
| `api_base` | `base_url` | 仅字段改名，值不变 |

## CLI 使用方法

完整命令与参数表见 CLI 参考（由 `--help` 实跑生成）。常用示例：

```bash
# 行情与代码
./tongstock quote 000001
./tongstock codes list -e sz -c stock
./tongstock codes stats --all

# 技术指标与筛选
./tongstock indicator --code 000001 --type day --json --days 5
./tongstock screen --codes "000001,600519" --type day --signal golden_cross

# K 线：默认最近 500 根，--all 取全部历史
./tongstock kline 000001 --type day
./tongstock kline 000001 --type day --all

# 决策流水线
./tongstock select run
./tongstock position decide
./tongstock automation run

# 一致性参数：--consistency=require_fresh（默认）、allow_stale、cache_only、--refresh
```

一致性参数：`--consistency=require_fresh`（默认）、`allow_stale`、`cache_only`，以及 `--refresh`。`--refresh` 不能与 `cache_only` 同用。

## 配置

`~/.tongstock/config.yaml` 首次运行自动生成：

```yaml
tdx:
  # hosts:
  #   - "124.71.187.122:7709"

cache:
  backend: sqlite
  dir: ~/.tongstock/cache

database:
  driver: sqlite3
  dsn: ~/.tongstock/cache/tongstock.db
```

`~/.tongstock/indicator.yaml` 首次运行 `indicator`/`screen` 时生成，支持 `defaults` / `categories` / `overrides` 三层，优先级为 **per-stock override > category override > defaults**。

旧配置里的 `server:` 段（端口/监听地址/令牌）已失效，删除即可；没有环境变量覆盖项。

## 项目结构

```
tongstock/
├── cmd/
│   ├── cli/                  # CLI 传输适配器
│   └── tongstock-desktop/    # MyGo 原生 UI 入口
├── internal/
│   ├── core/                 # 共享装配内核、TaskRunner、后台 scheduler
│   ├── background/           # 后台任务领域服务装配
│   ├── desktop/              # Facade 与原生视图
│   ├── app/stockdata/        # DB-first 应用服务、新鲜度、同步与事务
│   ├── methods/              # 方法编译、验证与库
│   ├── methodregistry/       # 方法状态机与证据门槛
│   ├── methodresearch/       # AI 研究：抓取来源、声明、冲突与变体
│   ├── selection/            # 每日选股
│   ├── positiondecision/     # 持仓卖出判断
│   ├── simtrading/           # 模拟炒股
│   ├── dailyreview/          # 每日复盘
│   ├── dashboard/            # 今日决策读模型
│   ├── aisession/            # AI 助手会话与工具目录
│   ├── discovery/            # 候选规律发现
│   └── paradigm*/            # 范式研究与晋级
├── pkg/
│   ├── storage/              # SQLite 连接和版本化迁移
│   ├── tdx/                  # TDX 协议、连接池和上游适配
│   ├── newsfeed/             # 资讯抓取与索引
│   └── watchlist/            # 自选股
├── skills/                   # 随仓库发布的 Skills 定义
└── site/                     # 官网与文档站（静态托管，不嵌入二进制）
```

本地与 CI 使用同一个质量入口：

```bash
make check
```

串联格式基线、单元测试、竞态检测、架构静态门禁（`go run ./cmd/cli arch check`）与迁移幂等测试。

## 技术栈

- **Go 1.27.3+** / **spf13/cobra**
- **egoist/mygo**（精确锁定 beta 版本）— 原生桌面 UI、打包、签名与自动更新
- **TDX 协议** / **mattn/go-sqlite3**（CGO）
- **gopkg.in/yaml.v3**

## 数据来源

数据来源于通达信官方行情服务器（端口 7709），仅供学习交流使用，请勿用于商业用途。

## 许可证

MIT License，全文见 [LICENSE](LICENSE)。

## 注意事项

1. 本项目仅供学习研究使用
2. 请遵守通达信的服务条款
3. 行情数据可能有延迟，不建议用于实盘交易