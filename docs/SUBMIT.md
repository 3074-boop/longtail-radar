# Submission copy — Long Tail: AI Agents with Coingecko Data

The form has five required fields and one checkbox:

| field | what goes in |
| --- | --- |
| Link to Your Submission* | `https://github.com/3074-boop/longtail-radar` (or the Loom if you prefer the video as the entry point) |
| Tweet Link | optional — post the Loom on X and paste it here; sponsors do repost |
| Public GitHub repository* | `https://github.com/3074-boop/longtail-radar` |
| Demo video (≤3 min)* | your Loom / YouTube / X link — must be viewable by anyone with the link |
| Project name and one-line pitch* | see below |
| checkbox | confirm scope reviewed — the project enters **this** track only |

## Project name and one-line pitch

Recommended (≈200 chars):

> **Long Tail Radar** — an autonomous desk that ranks Coingecko's long-tail coins by abnormal volume and turnover, explains every number with a source-linked memo, and executes on Solana through the user's own wallet.

Shorter (≈120 chars), if the field is tight:

> **Long Tail Radar** — Coingecko-driven anomaly desk for Solana's long tail: source-linked memos, real SPL mints, wallet-signed swaps.

Longest (≈300 chars), if there is room:

> **Long Tail Radar** — a Go agent that watches Coingecko's long-tail market, ranks coins by volume z-score, turnover and 24h move, writes a memo where every figure links to its Coingecko source, resolves the SPL mint via platforms.solana, and lets the trader sign a Jupiter swap. No fake data, no auto-buy.

## What the judges will actually check (and where it is)

- Runs by itself: `go run ./cmd/radar -demo` — no key, no network, deterministic.
- Coingecko drives the product: `/coins/markets` + `/coins/{id}/market_chart` for scoring,
  `/coins/{id}` `platforms.solana` for the tradeable mint.
- Solana: Jupiter quote → swap → the user's wallet signs; server holds no key.
- README is the runbook; `go test ./...` is green on a clean clone.

## Optional: Tweet draft

> Long-tail coins move before anyone is watching. Built Long Tail Radar for the @coingecko ×
> @SuperteamEarn hackathon: it ranks Coingecko's long tail by volume anomaly, writes memos where
> every number links to its source, and executes on Solana with your own wallet signing.
> repo → github.com/3074-boop/longtail-radar

## Optional: follow-up email if the Analyst key has not arrived

Subject: Long Tail hackathon — API access application status (yuh1898@gmail.com)

> Hi Coingecko team,
>
> I applied for complimentary Analyst access for the Long Tail hackathon on 11 December using
> yuh1898@gmail.com (Superteam Earn: superteam.fun/earn/t/kellyh). I have not received a key yet
> and the submission deadline is 15 December, so I wanted to check whether the application went
> through and whether anything else is needed from me.
>
> Project: Long Tail Radar, an autonomous anomaly desk for Solana's long tail (repo:
> github.com/3074-boop/longtail-radar). Track: AI Agents.
>
> Thanks,
> Kelly H
