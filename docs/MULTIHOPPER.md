# MultiHopper 集成（路由/多头转账）

本目录记录 MultiHopper 的接入方式，以及它在 Long Tail Radar 里可复用的位置。
代码：`internal/mh`（客户端）、`internal/api/multihop.go`（HTTP 端点）。

## 它是什么

MultiHopper 做的是**多跳转账**：一笔付款被拆到多个中间 hop 上，收款方在总结算落地前就能动用资金。
它不是 DEX 聚合器，API 的主线是 transfer（报价 → 准备交易 → 上报签名 → 监听状态），
百分比费用 0.5%，其中 0.25% 可返还给集成方（按其竞赛条款：全额费交易额 0.25%）。

## 环境与密钥

| 环境 | Base URL | Key 前缀 |
|---|---|---|
| devnet | `https://devnet.multihopper.com` | `mh_test_...` |
| mainnet | `https://multihopper.com` | `mh_live_...` |

两套 key **不通用**，`internal/mh.New()` 会根据前缀自动选择 base URL。
没有 key 时所有调用返回 `401 MH_001 "Invalid or missing API key"`。

## 转账流程（4 步）

```
1. POST /api/v1/transfers                        -> 报价，status=awaiting_signature
2. POST /api/v1/transfers/{id}/prepare           -> 交易包（routeInitTxs / orchestratorInitTx / sessionInitTxs / keeperFundingTx）
   ↑ 先签并广播 keeperFundingTx，立刻上报 keeperFundingSignature
3. POST /api/v1/transfers/{id}/confirm-broadcast -> 上报其余签名，status=processing
4. GET  /api/v1/transfers/{id}                   -> 生命周期状态（也可用 webhook）
```

可选：`POST /api/v1/transfers/estimate` 在创建前先问费用（`percentFeeBps` / `totalFlatFeeLamports` / `usdEquivalent`）。

## 本项目里的用法

`radar` 增加了一个可选端点，未配置 key 时返回 503，不影响其余功能：

```bash
# devnet 试跑（demo 数据下 mint 用 SOL 占位）
MULTIHOPPER_API_KEY=mh_test_xxx RADAR_PROXY=http://127.0.0.1:7897 \
  ./radar.exe -demo -addr 127.0.0.1:8081

curl "http://127.0.0.1:8081/api/mh/estimate?id=aurora&amount=25000000&hops=7&decimals=6"
```

真实返回（无有效 key）：

```json
{"error":"multihopper: http 401: {\"error\":{\"code\":\"MH_001\",\"message\":\"Invalid or missing API key\",\"requestId\":\"...\"}}"}
```

参数：`id` 为榜上币种 id（真实模式会先解析 SPL mint），`amount` 为最小单位的整数，`hops` 1–20（默认 7），`decimals` 0–18（默认 6）。

## 完整付款链路（尚未接到 UI）

`internal/mh` 已实现 `Create / Prepare / ConfirmBroadcast / Get`，但**没有**接到前端执行面板，
原因写在下面。要接通只需在 `web/index.html` 的执行区加一步：拿到 `PrepareResult.PreparedTxs`
后用钱包逐笔签名、按顺序广播，把签名回填 `Broadcast`。

## 为什么暂时不冲 MultiHopper 赏金

- 提交要 1 credit，当前账户余额为 0；积分只能靠邀请好友提交作品获得。
- 硬门槛：必须先用集成 MultiHopper 的产品跑出 **≥ $100,000 生产环境费后交易额**（devnet 不算），
  且官方明写「DO NOT SUBMIT A PROJECT UNTIL YOU HAVE INTEGRATED MULTIHOPPER」。
- 换算下来 $100k ≈ 2,000 笔 $50 或 100 笔 $1,000 的真实兑换，没有现成流量入口基本做不出来，
  保底第一也只有 $3,000。

结论：先把集成做成可复用模块（本目录），等有流量入口再上线冲量，而不是为参赛硬造交易。
