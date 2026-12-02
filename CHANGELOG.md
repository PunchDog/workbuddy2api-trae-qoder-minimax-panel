# 变更日志

## 2026-12-02（未发布）

### opencode-go 并入统一 `/v1` 入口

- opencode-go 不再有独立入口：在 `/v1/chat/completions` 或 `/v1/responses` 里把 `model` 写成 `opencode:<模型ID>` 即可调用，响应与用量口径与其他模型一致。
- 鉴权统一由 `/v1` 的 `withAuth` 承担，移除转发层原有的本机回环限制。
- 前缀识别与通道开关解耦：`opencode.enabled=false` 时带前缀的请求回 503 `opencode_disabled`。

## 2026-11-04（v1.15.5 – v1.15.8-panel）

### Qoder 额度归属：改成只说有证据的话

- 旧实现对 `claimed` / `already` / `claimable` 一律回 `shared_person`，于是每个号都挂着「服务端判定同人」——但实测服务端从没判过这两个号同人：两号看到同一条 campaign，`grantId` / `claimedAt` 各不相同，各自 +100，余额也各自独立。现在只有拿到本号自己的 `grantId` 才叫 `isolated`，只有服务端明确回 `SAME_PERSON_ALREADY_CLAIMED`（或额度归属另有其人）才叫 `shared_person`，其余一律 `unknown`（归属未核实）。
- POST 侧补上 `already` 的只读归属探测（`GET .../campaigns/{cid}/reward`）：上游对同一人组的所有号返回同一条已领活动，「already」不等于「本号领过」。不问就会出现「同一个号两个说法」和「+100 虚记」。
- 不再拿 `agentAccountScope` 猜分组（实测两个号 scope 不同却共享一份额度）；号池里的 scope 改为按账号自身解析（原来读的是主文件的 scope，会记错号）。
- 「本次尝试」块不再逐号重列上方表格已有的状态与积分，只画汇总（分桶计数 / 实际入账 / 额度组 / 本轮顺序）。

### 可观测与首屏

- Qoder 每日活动不是 10:00 准时下发，而「上游还没下发」此前完全静默（日志一条都没有）。现在 `pending` 也留痕，活动窗口内的重试节奏加密到 5 分钟。
- 面板进页慢：首屏三条渲染链各自独立请求同一批慢接口（`qoder/usage` 被并发打 4 次、`workbuddy/usage` 3 次，最慢的 `checkin-status` 2.6s）。现在前端合并在途请求，服务端加 15s 短 TTL 缓存。

## 2026-11-11

### Qoder 每日额度

- 修复「已下发被误判未下发」：面板不再把 runtime-info 环境码固定为国际版 3，改为按账号自动尝试 3 / 0；哪个环境能看到当天 `CLAIM_BENEFIT`，就用哪个环境领取。
- 每个账号确认可用的环境码写入 `qoder_accounts.json` 的 `runtime_env`，后续扫描与签到直接复用，不再重复探测。
- `runtime-info.exe` 结果增加 10 分钟缓存，减少每次扫描重复启动进程（单次约 3-4 秒）。
- 签到成功日志改为 `<邮箱> 邮箱实测成功：+N Credits（环境码、活动、领取时刻）`，直接写明是哪一个邮箱，不用含糊指代。

### 积分构成

- Trae / Qoder 积分构成改为与 WorkBuddy 一致的条形卡片：大号剩余额度、构成条、图例。
- Trae 同类积分包合并为一段（如「签到奖励 x29」），避免几十个日包把图例撑爆。
- 签到奖励、最近到期 / 不过期信息以文字展示在卡片底部；Qoder 显示 `+100 Credits/日` 与上游到期时间（9999-12-31 视为不过期）。
- Qoder 不再只显示当前登录号，改为号池逐号查询并展示。

### 核账记录

- 两个 Qoder 账号 2026-11-11 均从上游拿到独立 grant：
  - `2108643821@qq.com`：`01a1c862-5fec-750c-9f58-6a3802f5d057`，+100 Credits，10:14:12。
  - `xu20060420fan@gmail.com`：`01a1caf0-f1fe-76b5-9ea0-38b3dacb2cf0`，+100 Credits，22:09:10。
- 附加包额度：`2108643821@qq.com` 2100 / 已用 0 / 剩余 2100；`xu20060420fan@gmail.com` 1500 / 已用 558 / 剩余 942。
