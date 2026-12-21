---
title: 发布与数据目录
description: CLI 与桌面端的发布流程、Docker 镜像用途、数据备份与迁移、以及文档站的静态托管配置。
---

## 发布产物

WAN-418 之后只有两类产物，没有 HTTP 服务、端口或令牌：

| 产物 | 发布方式 | 内容 |
| --- | --- | --- |
| CLI | 推送 `vX.Y.Z` 标签触发 `.github/workflows/release.yml` | linux / darwin / windows 的原生二进制归档 |
| 桌面端 | 同一个 `vX.Y.Z` 标签触发同一 workflow | MyGo 原生安装包 + 签名自动更新，由 `mygo build --upload` 生成 |

只需推 `v*` 标签，不需要再单独打 `desktop-v*` 标签（历史 `desktop-v*` release 已废弃）。workflow 在构建前用幂等的 `gh release create vX.Y.Z --draft --latest=false` 预建 draft，CLI 归档与桌面安装包都进入同一个 `vX.Y.Z` draft，避免并行构建各自创建 release；桌面更新源也从这个 `v*` release 读取。构建结束后 `publish` job 自动执行 `gh release edit vX.Y.Z --draft=false`，把该 draft 转为正式 release（tag 含 `-` 的预发布版本追加 `--prerelease`）；在此之前 `releases/latest` 返回 404、资产对未认证用户不可下载。若 `publish` job 未运行，需手动补一步：`gh release edit vX.Y.Z --draft=false`。`workflow_dispatch` 手动触发只构建 CLI，不发布 release，桌面端仅由 `v*` 标签触发。自动更新需要使用 MyGo 的密钥对：公钥写进 `mygo.json`（由 CI 从 `MYGO_UPDATER_PUBLIC_KEY` 注入），私钥只作为仓库 Secret `MYGO_UPDATER_PRIVATE_KEY` 存在。

## Docker 镜像

镜像只跑 CLI（定时任务/批处理），不提供任何网络服务：

```bash
docker run --rm \
  -v "$HOME/.tongstock:/root/.tongstock" \
  sjzsdu/tongstock:latest quote 000001
```

标签由 `.github/workflows/docker-images.yml` 管理：`master` → `latest` + `sha-<短SHA>`，`v*` → `latest` + 版本标签。

自己构建：

```bash
make docker-build
make docker-push
```

`Dockerfile` 全程只依赖本仓库：Go 依赖走 `go mod download`，不再构建或嵌入任何前端产物。

## 数据备份与迁移

业务数据、缓存、read model 与同步水位都在同一个 SQLite 文件里：

```
~/.tongstock/
├── config.yaml
├── indicator.yaml
└── cache/tongstock.db
```

备份/迁移只需要复制 `tongstock.db`（桌面端与 CLI 共用）。升级前先退出桌面端，避免写锁冲突：

```bash
cp ~/.tongstock/cache/tongstock.db ~/tongstock-$(date +%F).db
```

旧配置里的 `server:` 段（端口/监听地址/令牌）已失效，删掉即可；其余字段保持不变。

## 文档站的静态托管（GitHub Pages）

`site/dist` 由 `.github/workflows/pages.yml` 部署，纯静态、无后端进程，也不嵌进任何二进制。Web UI 的 `/app/` 已随传输层删除。

站点里的下载清单（`src/data/downloads.json`）是构建期从 GitHub Releases 生成的快照，所以 `pages.yml` 同时挂在 `v*` 标签推送和 `release: published` 上：标签推送那一刻 release 还是 draft，清单会停在上一版；等 `publish` job 把 draft 转正后再重建一次才准确。自托管的 `sjzsdu/tongstock-site` 镜像（`docker-images.yml`）同理，release 发布时只重建站点镜像。即便某次重建没跑到，下载页也会在浏览器里用同一份规则（`site/src/lib/downloads.mjs`）核对最新发布并就地更新版本号、文件名、大小与链接，取不到数据时保持静态快照不变。

部署位置不写死在代码里，全部来自构建期变量：

| 变量 | 默认值 | 作用 |
| --- | --- | --- |
| `SITE_URL` | `https://<owner>.github.io` | 站点 origin（canonical、og:image、sitemap） |
| `SITE_BASE` | `/<repo>/` | 部署子路径，决定 Astro 的 `base` |
| `REPO_URL` | `https://github.com/sjzsdu/tongstock` | 仓库链接基址 |
| `ASTRO_TELEMETRY_DISABLED` | `1` | 关闭 Astro 遥测 |

命令行参数表由 `site/scripts/gen-cli-docs.mjs` 实跑 `tongstock --help` 生成，不手写。本地校验：

```bash
make cli
make site-check
```
