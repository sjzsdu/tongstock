# ADR 0002：单 `v*` tag 发布 CLI 与桌面端，并自动发布 Release

- 状态：Accepted
- 日期：2026-12-18
- 关联：WAN-414 复审 R2（WAN-432）、`.github/workflows/release.yml`

## 背景

初版发布流水线用两个 tag 前缀分别触发：`v*` 产出 CLI，`desktop-v*` 产出桌面端。版本号要打两遍，release 分成 `vX.Y.Z` 与 `desktop-vX.Y.Z` 两份，并把后者设为 `--latest=false`。MyGo 桌面端用 `updates.tagPrefix: desktop-v` 从独立的桌面 release 读更新清单。

这套双 release 布局带来三个问题：

1. MyGo 发布时会自行创建 `desktop-vX.Y.Z` tag，若继续监听该前缀会造成 workflow 自触发循环；
2. 流水线**只建 draft 从不发布**，全 draft 仓库的 `GET /releases/latest` 返回 404，已安装客户端拿不到更新清单，draft 资产对未认证用户也返回 404；
3. 桌面矩阵并行执行 `mygo build --upload`，MyGo 在目标 release 不存在时会各自 `gh release create`，产生竞态。

## 决策

1. **一个 `vX.Y.Z` tag 触发全部构建**：CLI 四平台与桌面三平台共用同一版本号，产物进入**同一个** `vX.Y.Z` release。不再监听 `desktop-v*`。
2. **MyGo `updates.tagPrefix` 设为 `v`**：桌面归档、更新 manifest 与 CLI 二进制同处一个 release；该 release 成为仓库的 latest，`releases/latest` 指向它。旧双 release 布局里「带 tagPrefix 的桌面 release 绝不能设为 latest」的告诫在单 release 布局下不适用。
3. **`desktop-release` 幂等预建 draft**：矩阵启动前用 `gh release view` 判存、`gh release create --draft --latest=false` 预建，三个平台上传到同一个已存在的 draft，消除竞态。
4. **`publish` job 自动转正式发布**：`needs: [cli, desktop]`，条件 `always() && startsWith(github.ref, 'refs/tags/v') && needs.cli.result == 'success'`；执行 `gh release edit "$VERSION" --draft=false`，tag 含 `-` 的预发布版本追加 `--prerelease`。桌面构建失败（例如缺签名密钥）不阻塞 CLI 发布。

## 结果

- 下载页与 MyGo 自动更新都能从 `releases/latest` 取到真实产物；
- `site/scripts/gen-downloads.mjs` 只选 **非 draft** 的最新 `v*` release，无已发布 release 时写空清单，页面显示「暂未发布」而非 404 链接；
- 旧的 `desktop-vX.Y.Z` release 全部废弃，不作为发布入口。

## 仍需注意

- 仓库必须配置 `MYGO_UPDATER_PUBLIC_KEY` / `MYGO_UPDATER_PRIVATE_KEY`，否则桌面 job fail-fast（CLI 不受影响）；macOS 对外分发另需 Apple Secrets。
- 本决策未做真实 tag 发布验证（密钥未配置），验证只覆盖 YAML 断言与脚本单测。
