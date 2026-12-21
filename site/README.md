# site/ —— TongStock 官网站点

落地页 + 使用文档的静态站。**与仓库其余部分硬隔离**：自带 `package.json` 与 lockfile，不参与 Go 构建，也不进入根 `Makefile` 的 `check` 门禁。WAN-418 后站点只做静态托管，CLI 与桌面端都不嵌入任何站点产物。

## 这是什么

- `/` 落地页：`src/pages/index.astro`，手写布局（不走文档主题）。
- `/docs/**` 文档站：Starlight（Astro）+ Markdown 内容集合，自带侧栏、全文搜索（Pagefind）、sitemap。
- 唯一的事实源：`src/config/site.ts`（对外链接、产品名、免责口径）。

TongStock 只有 CLI 与 MyGo 原生桌面端两种形态；没有 HTTP 服务、Web UI 或 API 契约页面。

## 构建

```bash
# 在仓库根执行（会先构建 CLI，因为文档里的参数表要实跑 --help）
make site

# 或者只在本目录里手动来一遍
cd site
pnpm install --frozen-lockfile
TONGSTOCK_BIN=/path/to/tongstock pnpm gen    # 生成 CLI 参考
pnpm build                                   # 产物在 dist/
node scripts/check-links.mjs                 # 死链自检
```

`ASTRO_TELEMETRY_DISABLED=1` 可关闭遥测（`make site` 已带上）。

## 哪些内容是生成的（不要手改）

| 文件 | 来源 | 生成器 |
| --- | --- | --- |
| `src/data/generated.json` | 源码统计 + `--help` | `scripts/gen-cli-docs.mjs` |
| `src/data/downloads.json` | GitHub Releases 的最新已发布 `v*` | `scripts/gen-downloads.mjs` |
| `src/content/docs/docs/usage/cli-reference.md` | `tongstock <cmd> --help` 实跑输出 | `scripts/gen-cli-docs.mjs` |
| `public/og.png` | 内联 SVG 模板 | `scripts/gen-og.mjs`（可选，产物已提交） |

`pnpm gen:check` 只比对不写盘，用来抓“代码变了但 CLI 文档没重新生成”。

下载清单的资产识别与版本排序只在 `src/lib/downloads.mjs` 里实现一次：构建期由
`gen-downloads.mjs` 调用，下载页的浏览器脚本也 import 同一份模块，在页面加载后
核对最新的已发布版本并就地更新链接（失败静默，静态快照照常可点）。

## 文档里的链接怎么写

用**站内绝对路径**（`/docs/usage/cli/`），不要用相对路径：Markdown 的相对链接按“源文件路径”解析，而 Astro 输出的是目录式 URL。

部署到子路径时，`src/integrations/base-links.mjs` 会在构建后统一给站内绝对链接补前缀。

## 部署

`.github/workflows/pages.yml` 把 `site/dist` 部署到 GitHub Pages，纯静态、无后端进程。部署位置来自构建期变量（`site.ts` 只提供默认值）：

自托管域名走 CI 的另一个 job（`docker-images.yml` 的 `build-site`）：用 `site/Dockerfile` 构建 `sjzsdu/tongstock-site` 镜像（Astro 产物 + nginx，`SITE_URL=https://tongstock.wnbgj.com`、`SITE_BASE=/`），由 deploy 仓库的 tongstock compose 挂到 Traefik。两条链路互不影响：Pages 用子路径，自托管用根路径。

| 变量 | 默认值 | 作用 |
| --- | --- | --- |
| `SITE_URL` | `https://<owner>.github.io` | 站点 origin（canonical / og:image / sitemap） |
| `SITE_BASE` | `/<repo>/` | 部署子路径，决定 Astro `base` |
| `REPO_URL` | `https://github.com/sjzsdu/tongstock` | 仓库及衍生链接的基址 |
| `ASTRO_TELEMETRY_DISABLED` | `1` | 关闭 Astro 遥测（CI 必需） |

`astro.config.mjs` 会拒绝「`SITE_URL` 带路径但 `SITE_BASE` 留空」这种自相矛盾配置。

## 自检脚本做了什么

- `scripts/check-links.mjs`：扫 `dist/` 里的 HTML 找死链。
- `scripts/check-theme.mjs`：主题与可读性自检（`pnpm check:theme`），含 WCAG AA 对比度与实际浏览器渲染检查；没装浏览器时明确打印「跳过」。
- `scripts/gen-cli-docs.mjs`：递归遍历 `--help`，解析命令树与 flag，生成 CLI 参考页。找不到二进制会直接失败。

## 维护约定

1. **参数禁止手写**，一律由脚本生成。
2. 手写文档只讲“为什么 / 怎么用 / 有什么坑”。
3. 不写收益率、胜率、准确率、用户量、客户 logo，也不做“实时”承诺；免责口径与仓库 README 一致，由 `src/config/site.ts` 单点定义。
