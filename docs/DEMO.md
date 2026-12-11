# 3-minute demo script

Record at 1440×900, browser zoom 100 %. Start the server **before** recording so the timer is
not spent on a cold start, but press "重新扫描" once on camera so the refresh is visible.

| time | on screen | narration |
| --- | --- | --- |
| 0:00–0:20 | dashboard, `DEMO` chip visible | "Long-tail coins move first and no one is watching them. This is an agent that watches the bottom 100 of Coingecko, 24/7, and only speaks when there is something abnormal." |
| 0:20–0:55 | ranking table, hover the score bars | "Score is 45 % volume z-score, 25 % turnover, 30 % 24-hour move. Flags are hard rules, not opinions: spike, pump, dump, thin liquidity, high turnover. Notice rank 2 is flagged thin-liquidity — a 79 % move on a $500k coin is not tradeable, and the radar says so instead of hiding it." |
| 0:55–1:40 | click AUR, memo opens | "Clicking a coin asks the agent for a memo. Every line is a fetched field with the Coingecko page that proves it — price, market cap, turnover, z-score. Nothing is inferred beyond what the data supports." |
| 1:40–2:05 | scroll to 判断 section | "The verdict is deliberately boring: pump-and-dump and news-driven spikes look identical at this stage. The agent tells you what to check, not what to buy." |
| 2:05–2:40 | trade panel, contract line, 获取报价 | "Coingecko also tells us whether the coin exists on Solana: `platforms.solana` gives the mint. Here it is SOL in demo mode, labelled as such. Quote goes through Jupiter; the transaction is built server-side and signed in my wallet — the server never touches a key." |
| 2:40–3:00 | terminal: `go test ./...`, then `CG_API_KEY=... go run ./cmd/radar` | "Same binary, one env var, live Coingecko data. Forty chart calls per refresh, sixty-second cache — it stays inside free-tier limits by design, because an agent that gets rate-limited at 3 a.m. is not autonomous." |

Optional B-roll (10 s): `go build ./...` output, `web/index.html` single file (no build step),
`.gitignore` line about not committing keys.

## Submission checklist

- [ ] repo public, `README.md` at root
- [ ] `go test ./...` green on a clean clone
- [ ] demo video ≤ 3 min, shows the DEMO flag honestly
- [ ] no API key anywhere in the repo (`grep -r "CG-" .`)
- [ ] submitted to the *Long Tail: AI Agents with Coingecko Data* track only
