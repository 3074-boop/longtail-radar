# Long Tail Radar — an autonomous anomaly desk for Solana's long tail

Long Tail Radar watches the small-cap end of the market on Coingecko, ranks coins by
**abnormal volume/turnover/price behaviour**, writes a **research memo where every number is
linked to its Coingecko source**, and — when the coin actually exists on Solana — lets you
quote and swap it through Jupiter with your own wallet signing.

Built for the **Long Tail: AI Agents with Coingecko Data** hackathon (Superteam × Coingecko).
Everything here was written inside the 2026-12-01 → 2026-12-15 build window.

## Why it is not another screener

Screens show numbers. This one is designed around two judging questions:

1. **Can it run by itself, reliably?** The scanner is a plain Go binary with one HTTP port, a
   60 s cache, a hard cap of 40 chart lookups per refresh (stays inside free-tier rate
   limits), and a deterministic demo source so the whole pipeline can be exercised without a
   key or network.
2. **Is every answer backed by data?** No claim is generated that is not derivable from a
   fetched field. The memo template only prints values that came back from Coingecko, and each
   line carries the exact coin page URL so a reader can verify it by hand. Demo data is
   labelled `DEMO` in the UI and in `README`; the server refuses to present synthetic numbers
   as live.

## How a signal is produced

```
Coingecko /coins/markets  ──┐
                            ├─► score.Score()  ─► ranked signals ─► agent.Memo()  ─► UI / API
Coingecko /coins/{id}/market_chart ─┘                │
                                                     └─► /coins/{id} platforms.solana → mint → Jupiter quote/swap
```

Score (0–100) = 45 % volume z-score + 25 % turnover + 30 % |24 h move|, with hard flags:

| flag | meaning |
| --- | --- |
| `volume_spike` | 24 h volume well above its 7-day hourly norm (z ≥ 2.5) |
| `pump_24h` / `dump_24h` | ±40 % within 24 h |
| `thin_liquidity` | market cap below $5 M — the move may not be tradeable |
| `high_turnover` | volume ≥ 50 % of market cap in 24 h |

The z-score uses a degenerate fallback when the trailing window is flat, so a dead-flat
history followed by a jump still fires instead of dividing by zero.

## Quickstart

```bash
# 1. demo mode — synthetic but deterministic data, no key, no network
go run ./cmd/radar -demo          # http://127.0.0.1:8080

# 2. live mode — Coingecko Analyst key from the hackathon programme
export CG_API_KEY=CG-xxxxxxxx
go run ./cmd/radar -plan analyst

# 3. if Coingecko/Jupiter are unreachable on your network, route only this
#    binary through a proxy (it is not required, it is a knob)
export RADAR_PROXY=http://127.0.0.1:7897
```

Tests:

```bash
go test ./...
```

Requires Go 1.21+. No third-party Go dependencies — the Coingecko client, the scorer and the
Jupiter proxy are all standard library, so `go build` cannot fail on a missing module.

## Environment

| variable | default | purpose |
| --- | --- | --- |
| `CG_API_KEY` | *(empty)* | Coingecko key. Empty ⇒ demo data, clearly labelled |
| `RADAR_PROXY` | *(empty)* | optional HTTP proxy for outbound Coingecko/Jupiter calls |

Flags: `-demo`, `-live`, `-addr :8080`, `-plan demo|pro|analyst`, `-web web`.

## HTTP API

| endpoint | what it returns |
| --- | --- |
| `GET /healthz` | `{"ok":true,"demo":false}` |
| `GET /api/signals?limit=20` | ranked signals, each with the numbers behind the score |
| `GET /api/memo?id=<coin-id>` | grounded markdown memo + the raw signal |
| `GET /api/mint?id=<coin-id>` | the coin's Solana mint via Coingecko `platforms.solana` |
| `GET /api/quote?inputMint&outputMint&amount&slippageBps` | Jupiter quote, proxied |
| `POST /api/swap` | Jupiter swap transaction for the user's wallet to sign |

## Solana integration

* **Asset mapping** — Coingecko `platforms.solana` gives the SPL mint for a ranked coin, so
  the trade panel never guesses a contract; coins with no Solana contract are shown as
  non-executable instead of falling back to a wrong token.
* **Execution** — `/api/quote` → `/api/swap` (Jupiter v1) builds a `VersionedTransaction`; the
  browser deserialises it, the **user's wallet signs**, and only then is it broadcast. The
  server never holds a key and never holds funds.
* **Demo mode** substitutes the SOL mint for synthetic coins and says so in the response
  (`"demo": true`), so the quote path can be demonstrated without implying a real contract.

## Layout

```
cmd/radar/          entry point, flags, proxy knob
internal/cg/        Coingecko client + deterministic demo source
internal/scan/      scoring engine (+ tests)
internal/agent/     memo generator — every line traceable
internal/api/       HTTP server, static files, Jupiter proxy
web/index.html      single-file dashboard (no build step)
```

## Honest limits

* A volume spike is not a buy signal. It is as often a pump-and-dump in progress; the memo
  says so explicitly and the UI has no "auto-buy" button. Autonomy stops at *finding and
  explaining*; execution always needs a human signature.
* Free/analyst tiers rate-limit `/coins/{id}/market_chart`; the scanner caps itself at 40
  lookups per refresh and caches for 60 s. Longer windows need a paid tier.
* Long-tail coins are frequently *not* on Solana at all; the radar still ranks them, and the
  trade panel disables itself for those.
