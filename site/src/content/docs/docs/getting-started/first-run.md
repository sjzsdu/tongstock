---
title: 首次运行与配置
description: ~/.tongstock/ 目录结构、数据库位置、主配置文件职责，以及桌面端与 CLI 共享数据的方式。
---

第一次运行 CLI 或桌面端时，程序会自动创建 `~/.tongstock/` 并写入默认配置，不需要手动初始化。

TongStock 不再监听任何 HTTP 端口，也不需要访问令牌。CLI 与桌面端是两种入口，进程内调用同一套内核，读写同一个本地数据库。

## 入口

- **桌面端**：从 Release 安装 macOS / Windows / Linux 原生应用；启动后从侧栏进入今日决策、持仓卖出、个股浏览历史等页面；个股详情从全局搜索、列表行或「个股浏览历史」的搜索框打开，K 线在个股详情页里。
- **CLI**：`./tongstock --help` 查看全部命令；`./tongstock quote 000001` 做一次查询。

文档站由 GitHub Pages 静态托管，与上述两个入口无关，也不会被嵌进二进制。

## 目录结构

```
~/.tongstock/
├── config.yaml          # 应用主配置：TDX 上游、缓存、数据库、可选的 Agent
├── indicator.yaml       # 指标参数：首次运行 indicator/screen 时生成
├── ui-state.json        # 桌面端窗口状态：最近浏览的股票与页面
├── attachments/         # 桌面端 AI 助手里粘贴或拖入的图片（用到时才创建）
└── cache/
    └── tongstock.db     # SQLite 单库：业务数据 + 缓存 + read model + 同步水位
```

`cache/tongstock.db` 是一份统一的 SQLite 数据库，业务数据、TTL 缓存、股票 read model 和各类同步水位都在同一个文件里——这决定了备份、迁移、排查都只需要处理一个文件。

## 主配置 `config.yaml`

首次生成的内容包含（节选，注释保留在文件里）：

```yaml
tdx:
  # hosts: 留空使用内置默认地址
  #   - "124.71.187.122:7709"

cache:
  backend: sqlite
  # dir: ~/.tongstock/cache

database:
  driver: sqlite3
  # dsn: ~/.tongstock/cache/tongstock.db
```

两条容易踩的规则：

1. **`driver` 只支持 `sqlite3`**，其余值不构成受支持的组合。
2. 旧配置里的 `server.port` / `bind_address` / `access_token` 已移除，留着也不会重新打开一个服务；请删掉以免误导。

没有环境变量覆盖项：配置合并优先级为 **`config.yaml` > 内置默认值**。

### Agent 配置

`config.yaml` 里还有一段被注释掉的 `agent` 配置，用于桌面端与 CLI 的 Agent 功能。不配置也能运行；启用后由 TongStock 自有的通用 LLM 适配层直连 OpenAI-compatible 端点，模型、`base_url`、`api_key_env`、`timeout` / `max_tokens` / `streaming` 以及按场景声明的默认角色都写在段配置里。

桌面端的「配置 → Agent」可以直接改这些字段，并内置 DeepSeek、OpenAI、OpenRouter、Ollama（本地）、vLLM（本地）五个服务商的端点与常用模型；密钥只填环境变量名，密钥本身由系统环境提供。字段说明见[系统：数据、验收与配置](/docs/desktop/system/#agent)。

旧字段 `backend` / `home` / `config` / `api_base` 已退役，仍保留它们会在加载配置时直接报错。字段对应关系见 README 的「Agent 配置迁移」。

## 指标参数 `indicator.yaml`

只在 `indicator` / `screen` 相关命令或视图首次计算时生成：

```yaml
defaults:
  ma: [5, 10, 20, 60]
  macd: { fast: 12, slow: 26, signal: 9 }
  kdj:  { n: 9, m1: 3, m2: 3 }
  boll: { n: 20, k: 2.0 }
  rsi:  [6, 14]
```

支持 `categories` 分组与 `overrides` 单股覆盖，优先级为 **per-stock override > category override > defaults**。完整说明见[指标口径](/docs/data/indicator-params/)。

## 换配置文件

```bash
./tongstock indicator --code 000001 --config configs/params.yaml
```

## 下一步

- [三步上手](/docs/getting-started/three-steps/) 走一遍主流程
- [发布与数据目录](/docs/ops/deploy/) 了解备份、迁移与自动更新
