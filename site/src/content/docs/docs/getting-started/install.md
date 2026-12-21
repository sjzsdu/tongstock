---
title: 安装
description: CLI 二进制、MyGo 桌面端安装包、源码编译、Docker 四条安装路径，以及各自的依赖前提。
---

预编译安装包见[官网下载页](/download/)。

## 前提

源码构建需要：

- **Go 1.27.3+**（`go.mod` 为准）
- C 编译器（内嵌的 `mattn/go-sqlite3` 需要 CGO）

二进制和安装包不需要 Go 或 Node。桌面端是 MyGo 原生 UI，无 webview、无浏览器运行时。

## 路径一：下载 Release

推一个 `vX.Y.Z` 标签，CLI 归档与桌面端安装包都进入同一个 `vX.Y.Z` release，流水线在构建结束后自动把它从 draft 转为正式发布（`releases/latest` 与公开下载链接随之可用）；如果该发布步骤未运行，维护者需手动执行 `gh release edit vX.Y.Z --draft=false`：

- **CLI**：`tongstock-<tag>-<goos>-<goarch>.tar.gz`（Windows 为 `.zip`），覆盖 linux / darwin / windows。解包后把 `tongstock` 放进 `PATH`。
- **桌面端**：同一个 `vX.Y.Z` release 里由 MyGo 打包的 macOS `.app`/`.dmg`、Windows 安装程序、Linux 包/安装脚本，安装后自动更新。不需要单独的 `desktop-v*` 标签（历史 `desktop-v*` release 已废弃）。桌面端签名配置未就绪时，release 里可能暂无安装包，此时请先用下方 CLI 或源码编译。

```bash
tar -xzf tongstock-vX.Y.Z-darwin-arm64.tar.gz
install -m 755 tongstock-vX.Y.Z-darwin-arm64/tongstock ~/.local/bin/tongstock
tongstock --help
```

## 路径二：源码编译（推荐给要改代码的人）

```bash
git clone https://github.com/sjzsdu/tongstock.git
cd tongstock

make cli        # ./tongstock
make desktop    # ./tongstock-desktop（开发构建，无签名/自动更新）
make check      # 格式化、测试、架构门禁、迁移测试
```

发布用的桌面安装包与自动更新由 `.github/workflows/release.yml` 调用 MyGo 的 `mygo build --upload` 生成；本地 `make desktop` 只验证能编译和启动。

装到用户目录：

```bash
make install          # 默认 ~/.local/bin，可用 BINDIR=/path 覆盖
```

仓库自带全部 Go 依赖，`go.mod` 里没有 `replace` 指向本地目录。

## 路径三：Docker

镜像只跑 CLI（定时任务/批处理），不提供 HTTP 服务、端口或令牌：

```bash
docker run --rm \
  -v "$HOME/.tongstock:/root/.tongstock" \
  sjzsdu/tongstock:latest quote 000001
```

本地构建：

```bash
make docker-build
make docker-push
```

## 装完先做什么

1. 桌面端从侧栏进入「今日决策」；或 `./tongstock sync daily --codes 000001` 后 `./tongstock quote 000001`。
2. 想用命令行验证一下：`./tongstock --help`。
3. 想把能力接进 AI 助手：`npx skills add sjzsdu/tongstock`，见 [AI 助手集成](/docs/usage/skills/)。

配置项与目录结构见[首次运行与配置](/docs/getting-started/first-run/)。
