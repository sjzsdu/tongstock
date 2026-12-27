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

- [安装](/docs/getting-started/install/) —— Release 产物、源码编译、桌面端安装包三条路径。
- [首次运行与配置](/docs/getting-started/first-run/) —— `~/.tongstock/` 目录与配置文件的职责。
- [三步上手](/docs/getting-started/three-steps/) —— 同步数据 → 今日决策 → 持仓卖出。

## 按使用方式

- [桌面端](/docs/getting-started/overview/) —— 侧栏五组入口：今日、行情、选股、交易、系统。
- [CLI 指南](/docs/usage/cli/) —— 行情、指标、板块、公司信息的命令行用法。
- [CLI 命令与参数参考](/docs/usage/cli-reference/) —— 由 `--help` 实跑输出生成，不手写。
- [决策流水线](/docs/usage/decision-pipeline/) —— 方法编译、每日选股、持仓判断的完整链路。
- [一致性模式](/docs/usage/consistency/) —— `require_fresh` / `allow_stale` / `cache_only` / `refresh`。

## 给集成方

- [AI 助手集成（Skills）](/docs/usage/skills/) —— `npx skills add sjzsdu/tongstock`。

## 数据与运维

- [数据来源](/docs/data/sources/)、[缓存与同步水位](/docs/data/cache-and-sync/)、[决策口径](/docs/data/decision-semantics/)。
- [发布与数据目录](/docs/ops/deploy/)、[质量门禁](/docs/ops/quality-gates/)。

:::note[文档的边界]
本站描述行为时以仓库现状（`master` 分支）为准。CLI 参数的事实源是二进制自身的 `--help` 输出，由 `site/scripts/gen-cli-docs.mjs` 同步到本站；若本站与它不符，以它为准。
:::
