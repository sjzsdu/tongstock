.PHONY: all cli desktop install clean check icons \
	fmt-check go-check go-arch-check go-migration-check \
	docker-build docker-push site site-check

# Default to ~/.local/bin for installation, which is the standard user binary directory
# Users can override with BINDIR environment variable if needed
BINDIR ?= $(HOME)/.local/bin
CLI_BIN := tongstock
DESKTOP_BIN := tongstock-desktop
GO ?= go
# 内嵌 gse 中文词典后二进制会到 70MB 量级，发布用构建默认剥掉符号表与 DWARF。
GO_BUILD_FLAGS ?= -ldflags "-s -w"
GOFMT ?= gofmt

# 自托管布局：Docker 镜像只跑 CLI（定时任务/批处理），不再有 serve。
DOCKER_IMAGE ?= sjzsdu/tongstock
DOCKER_TAG ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

all: cli

# WAN-418: the HTTP/Web transport (pkg/server, web/, pkg/web, pkg/site) is gone.
# The shipped artifacts are the CLI binary and the MyGo native desktop app.
# site/ stays as a standalone static documentation site; it is not embedded
# into either binary and is built/deployed by its own workflow.

# Unified quality check. All targets in `check` are blocking — any failure
# returns non-zero so CI/release never ships regressions.
check: fmt-check go-check go-arch-check go-migration-check

fmt-check:
	sh scripts/gofmt-baseline.sh $(GOFMT)

# Go unit + integration tests. Race tests are scoped to packages that actually
# exercise concurrency so the step stays bounded on developer machines.
go-check:
	$(GO) test ./...
	$(GO) test -race ./pkg/tdx/... ./internal/app/... ./internal/core/... ./internal/paradigmalert/... ./internal/desktop/... ./internal/backtest ./internal/quality

# Architecture static gates: dependency direction, import cycles, no
# mock/random/hardcoded in production, dead production callers, duplicate
# domain type owners.
go-arch-check:
	$(GO) run ./cmd/cli arch check --root .

# Storage migration idempotency and schema compatibility tests.
go-migration-check:
	$(GO) test ./pkg/storage/ -run Migration -v

cli:
	$(GO) build $(GO_BUILD_FLAGS) -o $(CLI_BIN) ./cmd/cli

# 桌面端开发构建。与 CLI 一样装进 BINDIR（默认 ~/.local/bin），构建完就能
# 在 PATH 里直接跑 `tongstock-desktop`。发布产物（签名、安装包、自动更新）由
# MyGo 的 `mygo build --upload` 在 release workflow 里生成，见
# .github/workflows/release.yml。
desktop:
	$(GO) build $(GO_BUILD_FLAGS) -o $(DESKTOP_BIN) ./cmd/tongstock-desktop
	mkdir -p $(BINDIR)
	install -m 755 $(DESKTOP_BIN) $(BINDIR)/$(DESKTOP_BIN)

# 应用图标：由母版 SVG 重绘产出（每个尺寸重新绘制，不是位图缩放）。
# macOS 的 icns 由系统的 iconutil 装配——小尺寸要用 ARGB 载荷，只有 macOS
# 的工具写得对；其余平台由生成器直接写出。
ICON_SVG := assets/icon-source/icon-concept-a.svg
ICONSET := assets/icons/tongstock.iconset

icons:
	$(GO) run ./cmd/icongen --svg $(ICON_SVG) --out assets
	@if command -v iconutil >/dev/null 2>&1; then \
		iconutil -c icns $(ICONSET) -o assets/icons/tongstock.icns; \
	else \
		echo "iconutil 不在 PATH 中，跳过 icns 装配（提交在仓库里的 icns 仍然可用）"; \
	fi

quality-check: cli
	./$(CLI_BIN) quality check --block

install: cli desktop
	mkdir -p $(BINDIR)
	install -m 755 $(CLI_BIN) $(BINDIR)/$(CLI_BIN)

clean:
	rm -f $(CLI_BIN) tongstock-desktop

docker-build:
	docker build -t $(DOCKER_IMAGE):latest -t $(DOCKER_IMAGE):$(DOCKER_TAG) .

docker-push: docker-build
	docker push $(DOCKER_IMAGE):latest
	docker push $(DOCKER_IMAGE):$(DOCKER_TAG)

# 官网站点（site/）：独立工具链，不进入上面的 check 门禁。CLI 文档的命令与
# 参数表仍由 `tongstock --help` 实跑生成（gen-cli），但 HTTP API 与旧 SPA 路由
# 已随传输层删除，不再生成。产物只在 site/dist，不进任何二进制。
SITE_DIR := site
SITE_BIN := $(CURDIR)/$(CLI_BIN)

site: cli
	cd $(SITE_DIR) && TONGSTOCK_BIN=$(SITE_BIN) ASTRO_TELEMETRY_DISABLED=1 pnpm gen
	cd $(SITE_DIR) && ASTRO_TELEMETRY_DISABLED=1 pnpm build
	cd $(SITE_DIR) && node scripts/check-links.mjs
	cd $(SITE_DIR) && node scripts/check-theme.mjs

site-check:
	cd $(SITE_DIR) && TONGSTOCK_BIN=$(SITE_BIN) pnpm gen:check
	cd $(SITE_DIR) && node scripts/check-links.mjs
	cd $(SITE_DIR) && node scripts/check-theme.mjs
