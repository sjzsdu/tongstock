# TongStock AI 投资研究与决策工具

TongStock 围绕两个问题组织产品：**今天买什么，以及持仓什么时候卖**。AI 负责提出和解释投资规律；确定性引擎使用真实 A 股数据完成编译、冻结、回测、证据审查、每日选股和卖出判断。没有足够数据或证据时，系统会拒绝推荐。

TongStock 只有两种形态：**本地 CLI** 和 **MyGo 原生桌面端**。没有 HTTP 服务、没有监听端口、没有访问令牌；文档站由 GitHub Pages 静态托管，不嵌进任何二进制。

## 三步使用

1. 桌面端从菜单进入「今日决策」，或 CLI 运行 `./tongstock select run`。候选会同时展示真实数据日期、方法证据、买入窗口、仓位上限和退出计划；空榜单表示当前没有方法通过门槛。
2. 桌面端「持仓卖出」窗口，或 `./tongstock position decide`，给出 `hold/watch/reduce/exit`。旧持仓没有原始方法血缘时会明确标为 `inferred`，停牌或 T+1 时不会假装已经卖出。
3. 方法验证口径属于方法本身：候选可分别提出观察窗口、目标幅度、价格基准和成功条件，验证统计该窗口内的目标命中率。历史验证没有点时市值序列时会 fail-closed，不用今天的市值回填过去。

CLI 与桌面端进程内调用同一个 DB-first 数据服务与共享内核 `internal/core`：先从 SQLite 检查数据与同步水位，结合日期、交易时段和交易日历判断新鲜度；缺失或过期时只从 TDX 同步缺失范围，同事务写入业务数据和水位，最后回读数据库。桌面端与 CLI 同时运行时通过文件锁串行化写操作。

## 功能特性

- **多端交付** - 本地 CLI 二进制 + MyGo 原生桌面端（无 webview、无端口）
- **实时行情** - 五档买卖盘、昨收价、内外盘、成交量/额
- **K 线数据** - 1/5/15/30/60 分钟与日/周/月/季/年 K 线，指数 K 线含涨跌家数
- **分时 / 分笔** - 当日及历史分时走势与成交明细
- **除权除息 / 财务 / F10** - 分红送配、核心财务指标、公司资料
- **板块与代码** - 行业/概念/地域板块、沪深北证券代码与分类统计
- **技术指标** - MA/MACD/KDJ/BOLL/RSI/量比，支持参数化与批量信号筛选
- **决策流水线** - 方法编译与验证、每日选股、持仓判断、自动任务
- **本地单库** - 业务数据、缓存、read model 与同步水位都在一个 SQLite 文件

## 安装

```bash
git clone https://github.com/sjzsdu/tongstock.git
cd tongstock

# 需要 Go 1.27.3+ 与 C 编译器（mattn/go-sqlite3 依赖 CGO）
make cli        # 构建 ./tongstock
make desktop    # 构建 ./tongstock-desktop（开发版，无签名/自动更新）
make check      # 格式、测试、架构门禁、迁移幂等

./tongstock --help
./tongstock sync daily --codes 000001
./tongstock quote 000001
```

发布产物来自同一个 `v*` 标签：CLI 二进制归档进入 `vX.Y.Z` draft release；MyGo 的 `mygo build --upload` 把 macOS/Windows/Linux 原生安装包与签名自动更新发到独立的 `desktop-vX.Y.Z` draft release（由 workflow 预建）。不需要再单独打 `desktop-v*` 标签。详见 [文档站「发布与数据目录」](site/src/content/docs/docs/ops/deploy.md)。

## Skill 使用（推荐）

```bash
npx skills add sjzsdu/tongstock
```

装好后可在 AI 助手里直接查询行情、K 线、财务，跑指标与批量筛选。Skills 通过 CLI 调用内核，不需要启动任何服务；首次使用需保证 `tongstock` 在 `PATH` 中。

## Agent 配置

模型访问统一走 TongStock 自有的 OpenAI-compatible 适配层，配置只有一组字段：

```yaml
agent:
  enabled: true
  provider: deepseek                          # provider 名称，用于诊断与默认密钥变量
  base_url: https://api.deepseek.com/v1       # OpenAI-compatible 端点
  api_key_env: DEEPSEEK_API_KEY               # 只写环境变量名，密钥不落盘
  model: deepseek-chat
  timeout: 60s                                # 可选，单次请求超时
  max_tokens: 4096                            # 可选，补全 token 上限
  streaming: true                             # 可选，优先流式返回
  defaults:
    chat: stock-analyst
    stock: stock-analyst
```

DeepSeek、通义（DashScope 兼容模式）、OpenRouter、Ollama、vLLM 都只需改 `base_url` + `model`（本地端点可不配 `api_key_env`）。

### Agent 配置迁移

旧的 agent 运行时已删除，遗留字段在加载配置时直接报错并给出迁移指引：

| 旧字段 | 新字段 | 说明 |
| --- | --- | --- |
| `backend` | — | 只剩一种运行时，删除该行 |
| `home` | `provider` / `base_url` / `model` | 运行时目录不再存在，模型直连 endpoint |
| `config` | `api_key_env` / `model` | 密钥改为环境变量名 |
| `api_base` | `base_url` | 仅字段改名，值不变 |

## CLI 使用方法

完整命令与参数表见 [CLI 参考](site/src/content/docs/docs/usage/cli-reference.md)（由 `--help` 实跑生成）。常用示例：

```bash
# 行情与代码
./tongstock quote 000001
./tongstock codes list -e sz -c stock
./tongstock codes stats --all

# 板块
./tongstock block files
./tongstock block show "沪深300" -f block_zs.dat
./tongstock block show --code 600519

# 技术指标与筛选
./tongstock indicator --code 000001 --type day --json --days 5
./tongstock indicator --code 000001 --type day --count 500 --config configs/params.yaml
./tongstock screen --codes "000001,600519" --type day --signal golden_cross

# K 线：默认最近 500 根，--all 取全部历史
./tongstock kline 000001 --type day
./tongstock kline 000001 --type day --all

# 决策流水线
./tongstock select run
./tongstock position decide
./tongstock automation run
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

```
~/.tongstock/
├── config.yaml
├── indicator.yaml
└── cache/tongstock.db     # 业务数据 + 缓存 + read model + 水位，备份只需此文件
```

旧配置里的 `server:` 段（端口/监听地址/令牌）已失效，删除即可；没有环境变量覆盖项。

## K 线类型

`1m`/`minute`、`5m`、`15m`、`30m`、`60m`、`day`（默认）、`week`、`month`、`quarter`、`year`。无法识别的类型会退回 `day`，不会报错。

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
│   └── paradigmalert/        # 范式条件扫描（原 HTTP 端点背后的逻辑）
├── pkg/
│   ├── storage/              # SQLite 连接和版本化迁移
│   └── tdx/                  # TDX 协议、连接池和上游适配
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

MIT License

## 注意事项

1. 本项目仅供学习研究使用
2. 请遵守通达信的服务条款
3. 行情数据可能有延迟，不建议用于实盘交易
