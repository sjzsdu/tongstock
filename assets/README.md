# 应用图标资产

概念 A（蜡烛决策），母版来自桌面端壳层设计：
`~/multica_design/tongstock/desktop-shell/visual/icon-concept-a.svg`，
复制到 `icon-source/icon-concept-a.svg` 作为仓库内的唯一事实源。

## 生成方式

```sh
make icons
```

生成器 `cmd/icongen` 读母版 SVG，在每个目标尺寸上**重新绘制**几何
（不是把 1024 位图缩放），因此小尺寸的描边与圆角都是按该尺寸重新算出来的。

两套几何：

| 几何 | 用途 | 说明 |
|---|---|---|
| 带边（padded） | macOS | 母版原样：图形占 824×824，居中于 1024 画布，四周 100px 透明边（824/1024 ≈ 80.5%，苹果网格） |
| 满幅（bleed） | Windows / Linux | 去掉透明边，圆角矩形铺满画布 |

macOS 的 `tongstock.icns` 由系统的 `iconutil` 装配：小尺寸条目要用 ARGB
载荷，PNG 载荷会被 IconServices 读成噪点，只有 macOS 的工具写得对。

## 产物

| 文件 | 用途 |
|---|---|
| `icon.png` | 打包读到的母版（1024，满幅几何）；MyGo 的 `icon` 字段 |
| `icons/tongstock.icns` | macOS 应用图标（16/32/64/128/256/512/1024，含 @2x） |
| `icons/tongstock.ico` | Windows 应用图标（16/24/32/48/64/128/256） |
| `icons/icon-16.png … icon-256.png` | Linux hicolor 尺寸阶梯（满幅几何） |
| `icons/icon-256-macos.png` | macOS 运行期图标（Dock） |
| `icons/icon-1024-macos.png` | 带边母版的位图 |
| `icons/tray-22-template.png`、`icons/tray-44-template.png` | macOS 菜单栏模板图（黑色 alpha，系统按深浅底色着色） |
| `icons/tray-32.png` | Windows / Linux 托盘图标（彩色） |

## 接线

- `mygo.json`：`icon` 指向 `icon.png`（Windows / Linux 的 exe、安装包与 deb 图标由它派生）；`macos.icon` 指向 `tongstock.icns`。
- `assets/assets.go`：把运行期要用的图标（应用图标、托盘图标）嵌进二进制，桌面端启动时设置 Dock / 窗口图标与托盘图标。
