---
title: FAQ
description: 数据目录、K 线条数、指标参数、F10 读取、财务单位——实际使用中最常撞到的几件事。
---

## 需要配置端口或令牌吗？

不需要。TongStock 不监听 HTTP 端口，也没有访问令牌。CLI 直接运行；桌面端是原生应用。文档站由 GitHub Pages 静态托管，与两者无关。

## K 线一次返回多少根？

`./tongstock kline` 的 `--count` 默认 500，`--all` 取全部历史。想看窗口可以用 `--start` 与 `--count` 同时指定；只给一个会退回全量，不会截断。

## `--days` 和 `--count` 有什么区别？

- `--count`：参与**计算**的 K 线数量（`indicator` 默认 250）
- `--days`：JSON 输出里**返回**多少天（默认 1）

想要“用长历史算、只要最近几天”，两个都给。

## 指标参数改了为什么不生效？

三层覆盖的优先级是 `per-stock override > category override > defaults`。先确认改的那一层没有被更高优先级覆盖；再确认改的是 `~/.tongstock/indicator.yaml`（不是仓库里的 `configs/params.yaml`）。临时用别的参数文件可以 `--config` 指定。

另外：改参数只影响之后新算的指标，不会改写已冻结的快照与已完成的方法验证。

## F10 的 `--block` 取到的内容不对？

历史上观察到多数 `block` 取值会落到同一份内容（常见是“股东研究”）。此时用 `./tongstock company` 先拿目录，再按文件名读取字节窗口；`start` / `length` 的单位是 **GBK 字节**，按字符算会切到半个汉字。

## 财务数据的单位是什么？

**千元**。净利润 `11691539` 表示约 116.9 亿元。做估值或增长率计算前先确认量纲，否则会差三个数量级。

## 数据存在哪？怎么备份？

`~/.tongstock/cache/tongstock.db`——一个 SQLite 文件同时装着业务数据、缓存、read model 与同步水位。备份它就是备份了全部数据；配置在 `~/.tongstock/config.yaml` 与 `indicator.yaml`。备份前先退出桌面端，避免写锁冲突。

## 页面能打开，但功能全是空的？

桌面端读的是本地数据库。先运行 `./tongstock sync daily --codes 000001`（或 `sync all`）同步数据，或在有网络的环境中启动桌面端；离线时会在界面上显示缓存状态。

## 为什么今天没有推荐？

这是正常结果。没有方法通过门槛时返回空榜单，并给出被排除原因分布。见[决策口径](/docs/data/decision-semantics/)——**空榜是结论，不是故障**。

## 新闻抓不到内容 / 返回 403？

公开源对高频请求会限流。拉长间隔，或先用数据库里已有的内容。

## 我装的是旧版本，某个命令不存在？

以二进制的实际输出为准：

```bash
tongstock --help
```

本站的[CLI 参考](/docs/usage/cli-reference/)由当前 `master` 构建的二进制 `--help` 生成，版本不一致时以你本地的为准。
