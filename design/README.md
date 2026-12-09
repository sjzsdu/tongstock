# design 索引

tongstock 的设计文档与效果图。**只放设计与评审产物，不含产品源码。**
状态：draft / review / approved / shipped。approved 需人类评审记录。

## 文档

| 路径 | 一句话 | 状态 | 关联任务 | 更新 |
|---|---|---|---|---|
| [00-context/design-system.md](00-context/design-system.md) | 颜色、字体、间距、圆角、动效、断点的实际取值与缺口 | draft | WAN-372 | 2026-12-09 |
| [10-product/tongstock/brief.md](10-product/tongstock/brief.md) | 产品定位、用户、核心链路、指标、范围与非目标 | draft | WAN-372 | 2026-12-09 |
| [20-ux/tongstock/flow.md](20-ux/tongstock/flow.md) | 两条主链路的分支、跨页流转与信息架构 | draft | WAN-372 | 2026-12-09 |
| [20-ux/tongstock/states.md](20-ux/tongstock/states.md) | 五个页面 × 六类状态的覆盖矩阵 | draft | WAN-372 | 2026-12-09 |
| [30-ui/tongstock/spec.md](30-ui/tongstock/spec.md) | 目标结构、组件规格、动效与可访问性基线 | draft | WAN-372 | 2026-12-09 |
| [40-visual/tongstock/](40-visual/tongstock/index.html) | 4 个关键页面的效果图，含空 / 错误 / 无权限 / 窄屏 | draft | WAN-372 | 2026-12-09 |
| [50-review/2026-12-09-tongstock.md](50-review/2026-12-09-tongstock.md) | 29 条问题，含位置、现象、影响、严重度、证据 | review | WAN-372 | 2026-12-09 |
| [60-decisions/ADR-0001-semantic-color-layer.md](60-decisions/ADR-0001-semantic-color-layer.md) | 把颜色拆成行情 / 动作 / 状态三层 | proposed | WAN-372 | 2026-12-09 |

## 效果图怎么看

1. 直接用浏览器打开 `40-visual/tongstock/index.html`（无需服务、无外部依赖）。
2. 底部切换条可切 默认 / 空 / 错误 / 无权限 / 加载，以及 375px 窄屏。
3. 数据全部在 `40-visual/tongstock/mock.js`，替换该文件即可换一套演示数据。

效果图是**目标态**，不是当前线上截图。与现状的差异见评审报告。

## 数字速览

| 项 | 数量 |
|---|---|
| 评审问题 | 29 条（P0 3 / P1 10 / P2 10 / P3 6） |
| 页面覆盖 | 4 个关键页 + 全局壳 |
| 状态覆盖 | 6 类全含（无权限为新增设计） |
| 建议先做 | R-01 卖出确认、R-02 成本口径、R-03 错误态、R-04 首屏顺序 |

## 仍缺的信息

| 缺口 | 为什么会挡住结论 |
|---|---|
| 无用户调研与行为数据 | 「首屏该放什么」目前靠启发式判断，无法用数据排序 |
| 无埋点与成功指标定义 | 无法验证改动是否真的缩短了决策路径 |
| 无浅色主题需求确认 | 深色单主题是现状，未确认是否为产品取向 |
| 无真实持仓字段确认 | R-02 的成本口径需要数量字段，仓库中未见 |
| 无设备分布 | 窄屏优先级按通用经验排序，非实测 |
