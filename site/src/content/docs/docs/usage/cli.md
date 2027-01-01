---
title: CLI 指南
description: 行情、指标、板块、公司信息的命令行用法。
---

CLI 覆盖行情、K 线、分时、分笔、除权除息、财务、指数 K 线、F10、自选股、模拟交易等全部数据与交易操作；桌面端调用同一套内核，只是把结果渲染成原生页面。

完整的命令与参数表见[CLI 命令与参数参考](/docs/usage/cli-reference/)，本页讲用法。

## 行情查询

```bash
./tongstock quote 000001
```

输出包含名称、最新价、开高低、成交量与成交额。多代码可以一起传。

## 股票代码列表

```bash
./tongstock codes list                 # 默认深圳市场
./tongstock codes list -e sh           # 上海
./tongstock codes list -e bj           # 北京
./tongstock codes list -e sz -c stock  # 只列股票
./tongstock codes list -e sz -c etf    # 只列 ETF

./tongstock codes stats                # 当前市场各分类统计
./tongstock codes stats --all          # 所有交易所
```

支持的分类：`all`、`stock`、`gem`（创业板）、`fund`、`etf`、`bond`、`index`。

## 证券数量与集合竞价

```bash
./tongstock count                       # 深圳（默认）
./tongstock count --exchange sh
./tongstock count --exchange bj

./tongstock auction 000001              # 集合竞价数据
```

## 自选股

```bash
./tongstock watchlist                          # 列出全部自选股
./tongstock watchlist add 600519 002714        # 添加（名称从本地 stockinfo 补全）
./tongstock watchlist add 300750 --group 行业 --note "长线观察"
./tongstock watchlist remove 600519
./tongstock watchlist group 600519 custom      # 改分组
./tongstock watchlist note 600519 "止损位 15.00"
./tongstock watchlist -g 行业 --json
```

自选股与桌面端「自选股」页面读写同一张表，`--group` 缺省是 `default`。

## 板块

```bash
./tongstock block files                          # 列出所有板块文件
./tongstock block list -f block_zs.dat           # 指数板块
./tongstock block list -f block.dat -t 2         # 按 Type 过滤
./tongstock block list -f block_fg.dat -s        # 按成分股数量排序
./tongstock block show "沪深300" -f block_zs.dat # 板块成分股
./tongstock block show "银行" -f block_fg.dat    # 模糊搜索
./tongstock block show --code 600519             # 反查个股所属板块
```

| 文件 | 内容 |
| --- | --- |
| `block.dat` | 综合板块 |
| `block_zs.dat` | 指数板块（主要指数成分股） |
| `block_fg.dat` | 行业板块 |
| `block_gn.dat` | 概念板块 |

## 技术指标

```bash
# 单股，表格输出
./tongstock indicator --code 000001 --type day

# JSON 输出，默认只返回最新一天
./tongstock indicator --code 000001 --type day --json

# JSON 输出，返回最近 5 天
./tongstock indicator --code 000001 --type day --json --days 5

# 用全部历史 K 线计算
./tongstock indicator --code 000001 --type day --all

# 指定参与计算的 K 线数量
./tongstock indicator --code 000001 --type day --count 500

# 自定义参数文件
./tongstock indicator --code 000001 --type day --config configs/params.yaml
```

输出包含 K 线 + MA(5/10/20/60/120) + MACD(DIF/DEA/HIST) + KDJ(K/D/J) + BOLL(UPPER/MID/LOWER) + RSI(6/12/24) + 量比，以及最新信号（金叉/死叉/超买/超卖/多头排列/空头排列等）。

:::note[`--days` 和 `--count` 不是一回事]
`--count` 决定**参与计算**的 K 线数量，`--days` 决定**返回**多少天。要“多给我几天结果”用 `--days`；要“用更长历史算指标”用 `--count`。
:::

## 批量信号筛选

```bash
# 指定代码列表
./tongstock screen --codes "000001,600519,000858" --type day --signal golden_cross

# 从文件读代码（每行一个）
./tongstock screen --file codes.txt --type day --signal oversold

# 并发池大小（默认 10）
./tongstock screen --codes "000001,600519" --pool 5
```

可用信号：`golden_cross`、`death_cross`、`overbought`、`oversold`。

## 公司信息与财务

```bash
./tongstock company 000001                         # F10 目录
./tongstock company-content 000001 --block "公司概况"  # 按块名取内容
./tongstock finance 000001                         # 财务指标
./tongstock xdxr 000001                            # 除权除息
./tongstock stockinfo 000001                       # 本地库里的股票基础信息
```

## 资讯

```bash
./tongstock news query 000001       # 某只股票的最新资讯
./tongstock news fetch              # 手动抓取入库
./tongstock news reindex            # 用当前实体识别规则重建新闻-股票关联
./tongstock news summarize 000001   # 交给 AI 简报员输出一份简报

./tongstock topic                   # 当日热点，默认今天
./tongstock topic 2026-03-27 -n 20 --wide
```

`news query` 默认只保留标题命中或数据源原生关联的强相关资讯，`--all-mentions` 才包含正文提及。资讯来源见[数据来源](/docs/data/sources/)。

## 模拟炒股

```bash
./tongstock sim account create --name 默认账户 --cash 1000000
./tongstock sim account list
./tongstock sim buy 600519 --qty 100 --reason "突破新高"
./tongstock sim sell 600519 --qty 100
./tongstock sim positions
./tongstock sim orders
./tongstock sim perf
```

模拟账户与真实持仓严格分开：独立账户、独立持仓与成交。下单按当前价成交，套用 T+1、涨跌停、最小交易单位、停牌与佣金/印花税等真实规则；取不到价格时拒单，不伪造成交。桌面端的「模拟炒股」页与这些命令读写同一套表。

## 市场快照

```bash
./tongstock market build 2026-03-27          # 构建当日 MarketSnapshot（可带 FeatureSnapshot）
./tongstock market freeze <snapshot_id>      # 冻结，之后任何修改都会失败
./tongstock market list                      # 列出快照
./tongstock market list ready                # 按 status 过滤
./tongstock market show <snapshot_id>        # 或 show <date> <universe>
./tongstock market report <snapshot_id>      # 导出 JSON 报告
./tongstock market features <snapshot_id>    # 在 ready 快照上构建 FeatureSnapshot
```

`build` 的默认口径是 `--universe universe_usable`、`--coverage 0.99`、`--max-gapped 50`、`--adj forward`；覆盖率或缺口不达标时快照不会进入 `ready`，下游选股与验证不会引用它——这是 fail-closed 在数据层的体现。

## 同步、回填与对账

```bash
./tongstock stockinfo sync                     # 先补齐本地证券主数据
./tongstock sync daily --codes 000001,600519   # 指定代码日 K
./tongstock sync all                           # 全市场日 K（代码表来自本地 stockinfo）

./tongstock backfill states                    # 按股单遍回填四维每日状态（只读本地行情）
./tongstock backfill states --codes 000001 --verify

./tongstock reconcile asof --date 2026-03-27   # 旧快照路径与 as-of 读取路径对账
```

`backfill` 只写派生状态，`reconcile` 只打印差异（退出码 `0` 一致、`1` 有差异、`2` 运行失败）；两者都不写入正式的选股与持仓结果。

## 架构质量门

```bash
./tongstock arch check --root .
```

检查依赖方向、导入循环、生产代码里的死调用者、重复领域类型，以及生产路径中的 mock / 随机数 / 硬编码结果。`make check` 跑的是同一条门禁，细节见[质量门禁](/docs/ops/quality-gates/)。

## 全局参数：一致性模式

所有数据命令都接受同一组全局参数：

```bash
./tongstock quote 000001 --consistency=cache_only
./tongstock indicator --code 000001 --type day --refresh
```

- `--consistency`：`require_fresh`（默认）、`allow_stale`、`cache_only`
- `--refresh`：强制从 TDX 刷新后再读库（不能与 `cache_only` 同时使用）

语义与错误处理见[一致性模式](/docs/usage/consistency/)。

## 环境差异：装好的版本 vs 仓库构建

`make install` 装到 `~/.local/bin` 的二进制与仓库里 `./tongstock` 是同一个程序。如果你发现某个命令不存在，先确认版本：

```bash
tongstock --help | head -30
```

以 `--help` 的实际输出为准——本页描述的是仓库 `master` 上的命令集。
