# ADR 0001：正式存储后端限定为 SQLite

- 状态：Accepted
- 日期：2026-07-28
- 恢复：2026-12-18（原文件在 `26c32fc` 的文档清理中误删，决策不变，内容按现行 SQLite-only 口径重写）

## 背景

旧代码暴露 SQLite、PostgreSQL、MySQL 方言分支，但建表、迁移、占位符和连接生命周期分散在各 Store 中，没有任何非 SQLite 集成测试。这会制造“配置可选但运行不可靠”的假支持。

TongStock 是单机工具：CLI 与 MyGo 原生桌面端共享同一数据文件，数据规模与写并发适合 SQLite。WAN-414 的架构复审再次确认：**维持 SQLite-only，不上 Postgres/MySQL，也不随 Web 服务回归**。

## 决策

当前正式只支持 SQLite。`pkg/storage.New` 对其他 driver fail-fast。所有模块共享一个 App 持有的连接，所有 schema 变化进入版本化 SQLite migration。CLI 与桌面端由 Advisory Lock 避免双写 `database is locked`。

## 结果

- 获得可重复的事务、迁移、备份和旧库升级语义；
- 删除 `pkg/db` 重叠工厂和 MySQL/PostgreSQL 驱动依赖；
- 原有 Store 中残留的方言查询分支仅是迁移期兼容代码，不代表支持承诺；
- 配置文档不再展示不可用的 MySQL/PostgreSQL 示例；现行限制说明见 `site/src/content/docs/docs/reference/limitations.md`。

## 重新引入其他数据库的条件

必须先提供独立 storage adapter、完整版本化 migration、每个受支持方言的容器化契约测试、备份/恢复文档，以及 CI 质量门禁。不得仅添加驱动或零散 SQL 分支就宣称支持。
