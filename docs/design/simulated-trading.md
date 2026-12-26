# 模拟炒股（纸面交易）设计规划

> 本文档只描述设计与实施切片，不包含代码。实现时按切片推进，每切片单独验收。

## 1. 目标

- 在桌面端提供一个**虚拟账户**，用户用虚拟资金按真实 A 股行情买卖股票。
- 完整复用已有 A 股交易内核（`internal/trading`）：T+1、涨跌停、最小交易单位、停牌、佣金/印花税/过户费/滑点。
- 与「持仓与交易」页的真实成交记录**严格分离**：模拟账户独立存储、独立展示，不污染真实持仓。
- 跟踪现金、持仓、成交、订单、权益曲线与绩效指标。

## 2. 与现有能力的关系

| 现有能力 | 复用方式 |
| --- | --- |
| `internal/trading.ExecutionEngine` | 每个模拟账户持有一个引擎实例，加载其现金与持仓后执行订单 |
| `trading.CostModel` / `TradingConstraints` | 账户创建时冻结一份 `ConstraintsSnapshot`，保证可复现 |
| `pkg/trading.Store`（真实成交） | 不复用，模拟成交走新表，避免混淆 |
| `internal/ledger.PaperTradeEngine` | 仅作为信号驱动的前向模拟参考；用户驱动的模拟交易新建 `internal/simtrading` |
| 行情数据（`stockinfo` / `kline` / `stockdata`） | 下单时读取最新价格与涨跌停，不新增数据源 |
| `desktop.Facade` / shell 路由 | 新增 `SimTradingService` 接口与 `/sim` 路由 |

## 3. 领域模型

```go
// internal/simtrading
type Account struct {
    ID             string
    Name           string
    InitialCash    float64
    Cash           float64
    Status         string // active / archived
    Constraints    trading.TradingConstraints
    CostModel      trading.CostModel
    CreatedAt      time.Time
    UpdatedAt      time.Time
}

type Position struct {
    AccountID     string
    Code          string
    Name          string
    Quantity      int
    AverageCost   float64
    AccruedFees   float64
    BuyDate       time.Time
    LastPrice     float64
    UpdatedAt     time.Time
}

type Order struct {
    ID          string
    AccountID   string
    Code        string
    Side        trading.OrderSide   // buy / sell
    Type        trading.OrderType   // market / limit / stop
    Quantity    int
    LimitPrice  float64
    Status      string              // pending / filled / rejected / cancelled
    RejectReason string
    CreatedAt   time.Time
}

type Fill struct {
    ID          string
    OrderID     string
    AccountID   string
    Code        string
    Side        trading.OrderSide
    Quantity    int
    Price       float64
    Fee         float64
    ExecutedAt  time.Time
}

type EquityPoint struct {
    AccountID string
    Date      time.Time
    Cash      float64
    Value     float64 // 持仓市值
    Total     float64 // 总权益
}
```

## 4. 存储与迁移

新增迁移（版本 35，`simulated_trading`），五张表：

- `sim_account(id, name, initial_cash, cash, status, constraints_json, cost_model_json, created_at, updated_at)`
- `sim_position(account_id, code, name, quantity, avg_cost, accrued_fees, buy_date, last_price, updated_at, PRIMARY KEY(account_id, code))`
- `sim_order(id, account_id, code, side, type, quantity, limit_price, status, reject_reason, created_at)`
- `sim_fill(id, order_id, account_id, code, side, quantity, price, fee, executed_at)`
- `sim_equity_point(account_id, date, cash, value, total, PRIMARY KEY(account_id, date))`

索引：`sim_order(account_id, created_at)`, `sim_fill(account_id, executed_at)`, `sim_position(account_id)`。

设计取舍：账户与约束以 JSON 整块存储（与 `forward_run` 一致），持仓/订单/成交按列存储便于查询与聚合。

## 5. 服务层

新建包 `internal/simtrading`：

- `Store`：封装 SQLite 读写（CRUD + 列表）。
- `Service`：账户生命周期与下单编排，内部调用 `trading.ExecutionEngine`。
  - `CreateAccount(name, initialCash)`：写入账户，冻结约束快照。
  - `GetAccount(id)` / `ListAccounts()`
  - `ResetAccount(id)`：清空持仓/订单/成交/权益，现金回到初始值（需确认）。
  - `PlaceOrder(accountID, code, side, type, qty, limitPrice)`：
    1. 校验代码与数量；
    2. 加载市场快照（最新价、涨跌停、停牌、板块）；
    3. 构造 `trading.Order` 与 `trading.MarketSnapshot`；
    4. 调用引擎执行；
    5. 成交则更新账户现金与持仓，写入 `sim_fill`、更新 `sim_position`、追加 `sim_equity_point`；
    6. 拒绝则写入 `sim_order`（status=rejected）并返回拒绝原因；
    7. 限价单暂存为 pending，由 `RefreshPendingOrders` 在价格满足条件时执行。
  - `CancelOrder(orderID)`
  - `Positions(accountID)` / `Orders(accountID)` / `Fills(accountID)` / `EquityCurve(accountID)`
  - `Performance(accountID)`：总收益、收益率、最大回撤、胜率、已实现盈亏。
  - `RefreshPendingOrders(accountID)`：遍历 pending 限价单，条件满足时执行。

市场数据加载：优先使用 `stockinfo` 的最新价与涨跌停；若缺失，回退到当日 K 线收盘价，并把 `PriceKnown` 标记为 false 时拒绝下单（fail-closed，不伪造价格）。

## 6. 桌面端集成

### 6.1 Facade

- 新增 `SimTradingService` 接口（与 `HoldingsService` 平行），`Facade` 持有 `*simtrading.Store` 与 `*simtrading.Service`。
- Facade 方法：`SimAccounts`, `CreateSimAccount`, `ResetSimAccount`, `SimPlaceOrder`, `SimCancelOrder`, `SimPositions`, `SimOrders`, `SimFills`, `SimEquityCurve`, `SimPerformance`, `SimRefreshPending`。
- `withWriteLock` 包裹写操作。

### 6.2 路由与导航

- `shell.RouteSim = "/sim"`，标题「模拟炒股」，归属「决策」分组（在「持仓与交易」之后）。
- `MountSimPages(sh, svc)` 注册页面；`appmenu` 增加菜单项。
- `mount_order_test` 与 `palette` 白名单更新。

### 6.3 页面

单页多区块（参考 `holdings_page.go`）：

1. 账户选择/创建栏：下拉选择账户，按钮「新建账户」「重置账户」。
2. 账户概览卡片：初始资金、现金、持仓市值、总权益、收益率、最大回撤。
3. 当前持仓表：代码、名称、数量、成本、现价、浮动盈亏、盈亏%。
4. 订单/成交切换表：挂单、已成交、已拒绝。
5. 权益曲线图（复用 K 线图组件或简单折线）。
6. 交易对话框：代码、方向、类型、价格、数量、原因；提交后刷新。

### 6.4 入口集成

- 个股详情页：按钮「模拟买入」，预填代码并跳转 `/sim`。
- 今日决策页：可选「模拟跟单」开关（后续切片），默认关闭。

## 7. CLI（可选，切片 4）

```
tongstock sim account create --name "默认账户" --cash 1000000
tongstock sim account list
tongstock sim account reset <id>
tongstock sim buy <code> --qty 100 --price 12.34 [--account <id>]
tongstock sim sell <code> --qty 100 [--account <id>]
tongstock sim positions [--account <id>]
tongstock sim orders [--account <id>]
tongstock sim perf [--account <id>]
```

CLI 与桌面端共享 `simtrading.Service`，通过 `Facade` 或直接 service 调用。

## 8. 风控与规则

- 所有下单必须通过 `trading.ExecutionEngine`，不得绕过约束。
- 价格缺失时拒绝下单（fail-closed），不使用 0 或估算价。
- T+1：当日买入的股票当日不可卖出。
- 涨跌停：买入价触及涨停拒绝，卖出价触及跌停拒绝。
- 停牌：拒绝交易。
- 最小交易单位：100 股，向下取整；取整后为 0 则拒绝。
- 资金不足：拒绝买入。
- 持仓不足：拒绝卖出。
- 限价单：仅在价格满足条件时成交；pending 订单在页面刷新或后台调度时检查。

## 9. 非目标（本阶段不做）

- 真实券商对接、真实资金。
- 社交/排行榜/竞赛。
- 自动跟单（今日决策 → 模拟账户）作为默认行为；仅预留开关。
- 融资融券、期权、基金。

## 10. 实施切片

1. **存储与领域**：迁移 35 + `internal/simtrading` Store/Service + 单元测试（账户 CRUD、下单成交、拒绝、T+1、费用）。
2. **Facade 与服务装配**：Facade 字段、接口、`NewFacade` 装配、`withWriteLock`。
3. **桌面页面**：路由、导航、页面、交易对话框、账户管理。
4. **CLI 命令**：`sim` 子命令组。
5. **入口集成**：个股详情「模拟买入」、今日决策「模拟跟单」开关（默认关）。
6. **绩效与图表**：权益曲线、最大回撤、胜率、已实现盈亏汇总。

每个切片结束运行 `make check`，新增定向测试覆盖新增逻辑。

## 11. 验收标准

- 新建账户默认现金 100 万（可配置）。
- 买入 100 股某股票成功扣款并显示持仓；手续费正确扣除。
- 当日买入的股票当日卖出被 T+1 拒绝，错误信息明确。
- 涨停价买入被拒绝；跌停价卖出被拒绝。
- 停牌股票交易被拒绝。
- 资金不足时拒绝买入并提示所需金额。
- 重启应用后账户、持仓、成交、权益曲线完整恢复。
- `make check` 通过，迁移幂等。

## 12. 风险与注意事项

- 行情价格来源：`stockinfo.Price` 由同步更新，盘中可能为 0 或过期；下单前必须检查 `Price > 0`，否则 fail-closed。
- 并发：桌面端与 CLI 同时运行时通过文件锁串行化写操作，`Service` 内部加互斥锁。
- 限价单执行时机：避免在 UI 线程做网络/DB 重操作；pending 订单检查放在后台调度或页面刷新时。
- 数据库迁移幂等：新增表使用 `CREATE TABLE IF NOT EXISTS`，列变更使用 `ensureSQLiteColumn`。
- 不修改真实 `trades` 表与持仓聚合逻辑，避免回归。
