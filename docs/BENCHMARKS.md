# Benchmarks & Measurements (Yandex Station Mini 2, `aarch64`, 238 MB RAM)

All measurements below were recorded directly on a rooted **Yandex Station Mini 2** (`yandexmini_2`, Linux 4.9.68 `aarch64`) and via direct Copilot OAuth HTTP benchmarks.

## 1. Resource Footprint (with AirPlay PCM embedded)

| Component / Metric | Stock (`quasar-bridge v0.8.2` + `ytm-mcp`) | **YTM MCP Smart (`v1.0.0-rc.2/rc.3`)** | Delta |
| :--- | :---: | :---: | :---: |
| `quasar-bridge` (UPX 5.2.1 + AirPlay PCM) | `9,480,694` B | `9,551,718` B | `+71 KB` (adds native Copilot + guards) |
| `ytm-mcp` (UPX 5.2.1) | `7,733,408` B | `1,106,432` B | **`-6,626,976` B (-85.7%, ~7× smaller)** |
| **Combined binary footprint** | `17,214,102` B | **`10,658,150` B** | **`-6,555,952` B (-38.1%)** |
| **`quasar-bridge` RAM (`VmRSS`)** | `41,996 kB` | **`35,336 kB`** | **`-6,660 kB` (-15.9%)** |

## 2. Direct GitHub Copilot OAuth Latency (20× Keep-Alive Benchmark)

| Tier / Model | Endpoint | Success | `tool_t` min | `tool_t` median | `tool_t` p95 | `tool_t` max | Quota (`chat`) |
| :--- | :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `auto:fast` (`mai-code-2-flash`, cached `/auto`) | `/responses` | `20/20` | `0.828 s` | **`1.159 s`** | `1.621 s` | `1.694 s` | `0.0%` |
| `gpt-4.1` | `/chat/completions` | `20/20` | `0.961 s` | `1.640 s` | `1.989 s` | `2.180 s` | `0.0%` |

### A/B Comparison on 10 Tricky / ASR-Error / Contextual Commands
- `auto:fast` (`gpt-6-luna`): **10/10** tool-call accuracy, **`1.115 s`** median latency.
- `gpt-4.1`: **10/10** tool-call accuracy, `2.005 s` median latency.

## 3. Live Daemon 35-Query Benchmark (Realistic 1.5–2s Intervals)

Tested via `POST http://127.0.0.1:2704/diagnostics/api/query` across fairy tales, audiobooks, music, ASR typos, contextual rejections, and non-existent tracks:

- **Verified real playback (`status == "playing" && position_ms > 0`):** **`31 / 33` (`93.9%`)** *(up from `21 / 33` = `63.6%` before serialization, `waitForPlaying`, and queue fallback)*.
- **Negative queries (non-existent tracks):** **`2 / 2`** rejected cleanly without playing random music.
- **Latency (`35` queries):** `p50 = 4,103 ms` (`4.10 s`), `p95 = 18,904 ms` *(tail caused by multi-candidate retry when YouTube CDN returns `http-403` on 1 MiB preview chunks)*.
- **6-track problematic retest:** **`6 / 6`** playing (`p50 = 3,153 ms`, `p95 = 4,731 ms`).
- **Continuous playback (`90 s`):** `t=5s` `pos=13088ms`, `t=45s` `pos=53096ms`, `t=90s` `pos=98083ms` (`status=playing`, 0 drops).
- **`ytm-alice` daemon crashes across 40-query run:** **`0`**.
