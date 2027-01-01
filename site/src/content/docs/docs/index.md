---
title: TongStock 文档
description: TongStock 的安装、CLI 与桌面端使用方式、数据口径与运维文档。
template: splash
hero:
  tagline: 从安装到 CLI 参数，从指标口径到数据目录。全部内容对应仓库里的真实实现。
  actions:
    - text: 安装并跑起来
      link: getting-started/install/
      icon: right-arrow
      variant: primary
    - text: CLI 命令参考
      link: usage/cli-reference/
      icon: document
---

TongStock 围绕两个问题组织产品：**今天买什么**，以及**持仓什么时候卖**。AI 负责提出和解释投资规律，确定性引擎使用真实 A 股数据完成编译、冻结、回测、证据审查、每日选股和卖出判断；没有足够数据或证据时，系统会拒绝推荐。

TongStock 只有两种运行形态：**本地 CLI** 和 **MyGo 原生桌面端**。没有 HTTP 服务、没有端口、没有访问令牌；文档站单独静态托管，不嵌进任何二进制。

## 从这里开始

- [概览](/docs/getting-started/overview/) —— 产品解决什么问题、由哪几层组成、为什么「空榜单」是正常结果。
- [安装](/docs/getting-started/install/) —— Release 产物、源码编译、桌面端安装包三条路径。
- [首次运行与配置](/docs/getting-started/first-run/) —— `~/.tongstock/` 目录与配置文件的职责。
- [三步上手](/docs/getting-started/three-steps/) —— 同步数据 → 今日决策 → 持仓卖出。

## 桌面端

- [桌面端总览](/docs/desktop/overview/) —— 侧栏五组 17 个入口、搜索与快捷键、离线模式、自动同步。
- [今日：首页、决策与复盘](/docs/desktop/today/) —— 今天买什么、怎么把候选记进复盘。
- [行情：自选股、股票池、板块与资讯](/docs/desktop/market/) —— 关注的标的、条件池、浏览历史与资讯流。
- [个股详情与 K 线](/docs/desktop/stock/) —— 11 个 tab、AI 解读、趋势外推与周期分析的口径。
- [选股与研究](/docs/desktop/selection/) —— 方法库、信号筛选、AI 研究工作台与 AI 助手。
- [交易：持仓卖出与模拟炒股](/docs/desktop/trading/) —— 卖出决策怎么读、模拟账户怎么用。
- [系统：数据、验收与配置](/docs/desktop/system/) —— 证券主数据、质量门、市场快照与模型配置。

## CLI 与集成

- [CLI 指南](/docs/usage/cli/) —— 行情、指标、板块、模拟炒股与决策流水线的命令行用法。
- [CLI 命令与参数参考](/docs/usage/cli-reference/) —— 由 `--help` 实跑输出生成，不手写。
- [决策流水线](/docs/usage/decision-pipeline/) —— 方法编译、每日选股、持仓判断的完整链路。
- [一致性模式](/docs/usage/consistency/) —— `require_fresh` / `allow_stale` / `cache_only` / `refresh`。
- [AI 助手集成（Skills）](/docs/usage/skills/) —— `npx skills add sjzsdu/tongstock`。

## 数据与运维

- [数据来源](/docs/data/sources/)、[缓存与同步水位](/docs/data/cache-and-sync/)、[决策口径](/docs/data/decision-semantics/)。
- [发布与数据目录](/docs/ops/deploy/)、[质量门禁](/docs/ops/quality-gates/)。

:::note[文档的边界]
本站描述行为时以仓库现状（`master` 分支）为准。CLI 参数的事实源是二进制自身的 `--help` 输出，由 `site/scripts/gen-cli-docs.mjs` 同步到本站；若本站与它不符，以它为准。
:::
