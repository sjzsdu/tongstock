# design 索引

tongstock 的设计文档与效果图。**只放设计与评审产物，不含产品源码。**
状态：draft / review / approved / shipped。approved 需人类评审记录。

**当前状态**：第 1、2 步共 9 个 PR（#42–#51）已合入 master（`f8221ea`），绳墨评审通过；第 3+4 步已批准并拆为 2 个开发 issue（WAN-412、WAN-413），状态 shipped。

### 评审记录

- 2026-12-10 14:09 UTC · sjzsdu（人类）在 WAN-372 评论「通过」，批准方向与第 1 步拆分。评论 ID `01a26049-3fbf-7934-8e7b-4ce8fde19438`。
- 2026-12-10 14:06 UTC · 设计方向「把引擎主角换成用户决策闭环」获同一评论链认可。
- 2026-12-11 01:46 UTC · sjzsdu（人类）评论「拆吧」，批准第 2 步设计并拆任务。评论 ID `01a262c7-7e26-7870-8135-63baa8542d59`。
- 2026-12-15 09:49 UTC · 绳墨（代码评审）结论「通过，0 阻塞」：9 个 PR 合入 master，构建/类型/lint/192 测试全绿；收尾项归档为 WAN-411。
- 2026-12-15 10:26 UTC · sjzsdu（人类）评论「合入；继续拆吧，issue 的粒度大一点」，批准第 3+4 步合并拆分。评论 ID `01a2793c-d73f-7f25-845c-4a2ed005a0a8`。

## 文档

| 路径 | 一句话 | 状态 | 关联任务 | 更新 |
|---|---|---|---|---|
| [00-context/design-system.md](00-context/design-system.md) | 颜色、字体、间距、圆角、动效、断点的实际取值与缺口 | approved | WAN-372 | 2026-12-09 |
| [10-product/tongstock/brief.md](10-product/tongstock/brief.md) | 产品定位、用户、核心链路、指标、范围与非目标 | approved | WAN-372 | 2026-12-09 |
| [20-ux/tongstock/flow.md](20-ux/tongstock/flow.md) | 两条主链路的分支、跨页流转与信息架构 | approved | WAN-372 | 2026-12-09 |
| [20-ux/tongstock/states.md](20-ux/tongstock/states.md) | 五个页面 × 六类状态的覆盖矩阵 | approved | WAN-372 | 2026-12-09 |
| [20-ux/tongstock/step2-flow.md](20-ux/tongstock/step2-flow.md) | 第 2 步：主路径重排、空态协议、决策闭环 | approved | WAN-372 | 2026-12-10 |
| [30-ui/tongstock/spec.md](30-ui/tongstock/spec.md) | 目标结构、组件规格、动效与可访问性基线 | approved | WAN-372 | 2026-12-09 |
| [30-ui/tongstock/step2-spec.md](30-ui/tongstock/step2-spec.md) | 第 2 步：组件、动作/状态色 token、状态矩阵 | approved | WAN-372 | 2026-12-10 |
| [40-visual/tongstock/](40-visual/tongstock/index.html) | 4 个关键页面的效果图，含空 / 错误 / 无权限 / 窄屏 | approved | WAN-372 | 2026-12-09 |
| [20-ux/tongstock/tasks.md](20-ux/tongstock/tasks.md) | 第 1 步开发任务表（3 个 issue） | shipped | WAN-372 | 2026-12-10 |
| [20-ux/tongstock/step2-tasks.md](20-ux/tongstock/step2-tasks.md) | 第 2 步开发任务表（5 个 issue） | shipped | WAN-372 | 2026-12-11 |
| [30-ui/tongstock/step3-spec.md](30-ui/tongstock/step3-spec.md) | 第 3+4 步：术语词典、队列并入卡片、适配收口 | approved | WAN-372 | 2026-12-15 |
| [20-ux/tongstock/step3-tasks.md](20-ux/tongstock/step3-tasks.md) | 第 3+4 步开发任务表（2 个 issue） | shipped | WAN-372 | 2026-12-15 |
| [50-review/2026-12-09-tongstock.md](50-review/2026-12-09-tongstock.md) | 29 条问题，含位置、现象、影响、严重度、证据 | approved | WAN-372 | 2026-12-09 |
| [60-decisions/ADR-0001-semantic-color-layer.md](60-decisions/ADR-0001-semantic-color-layer.md) | 把颜色拆成行情 / 动作 / 状态三层 | accepted | WAN-372 | 2026-12-09 |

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
| 第 1 步 | 3 个 issue 已完成（WAN-390 / WAN-391 / WAN-392），见 [tasks.md](20-ux/tongstock/tasks.md) |
| 第 2 步 | 5 个 issue 全部 done（WAN-395～WAN-399） |
| 第 3+4 步 | 2 个 issue 已拆：WAN-412（P1）、WAN-413（P2，依赖 412） |
| 第 1 步范围 | R-01 卖出确认、R-02 成本口径、R-03 错误态、R-05 无权限态 |

## 仍缺的信息

| 缺口 | 为什么会挡住结论 |
|---|---|
| 用户验证延后 | 2026-12-15 决定：第 0 步用户验证方案先不做，等产品发布后由用户实际体验再验证；「10 秒说出今天买什么」仍是设计假设 |
| 无埋点与成功指标定义 | 无法验证改动是否真的缩短了决策路径 |
| 无浅色主题需求确认 | 深色单主题是现状，未确认是否为产品取向 |
| 持仓数量字段口径 | 后端 Ledger 已有 `quantity`，前端 `TradeInfo` 未暴露；已在 WAN-391 中处理 |
| 无设备分布 | 窄屏优先级按通用经验排序，非实测 |
