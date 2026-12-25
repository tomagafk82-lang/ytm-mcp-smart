# Benchmarks & Technical Measurements

All on-device measurements were recorded on a rooted **Yandex Station Mini 2** (`yandexmini_2`, Linux 4.9.68 `aarch64`, 238 MB RAM). **ARMv7** builds are compiled and UPX-packed in CI, and are currently **experimental** (not hardware-tested).

---

## 1. Resource Footprint (with AirPlay PCM Embedded)

| Component / Metric | Original (`quasar-bridge v0.8.2` + `ytm-mcp`) | **YTM MCP Smart (`v1.0.0-rc.4`)** | Delta |
| :--- | :---: | :---: | :---: |
| `quasar-bridge` (UPX 5.2.1 + AirPlay PCM) | `9,480,694` B | `~9,551,718` B | `+71 KB` (adds Copilot + TTS sync + guards) |
| `ytm-mcp` (UPX 5.2.1 + Morning Show TLS/RSS) | `7,733,408` B | `2,619,516` B | **`-5,113,892` B (-66.1%, ~3× smaller)** |
| **Combined binary footprint** | `17,214,102` B | **`~12,171,234` B** | **`-5,042,868` B (-29.3%)** |
| **`quasar-bridge` RAM (`VmRSS`)** | `41,996 kB` | **`35,072–39,168 kB`** | **`-6.7% to -16.5%`** |

---

## 2. Direct GitHub Copilot OAuth API vs Copilot SDK

| Method / Model | Endpoint | Success | `tool_t` min | `tool_t` median | `tool_t` p95 | `tool_t` max | Quota (`chat`) |
| :--- | :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| Copilot SDK (`node`, `fast`) | `runtime.node` (`176 MB`) | `20/20` | `0.953 s` | `2.567 s` | — | — | `0.2` / 24 req |
| **Direct OAuth `auto:fast`** (`mai-code-2-flash`, cached `/auto`) | `/responses` | `20/20` | `0.828 s` | **`1.159 s`** | `1.621 s` | `1.694 s` | `0.0%` (`199/200`) |
| **Direct OAuth `gpt-4.1`** | `/chat/completions` | `20/20` | `0.961 s` | `1.640 s` | `1.989 s` | `2.180 s` | `0.0%` (`199/200`) |

- **Direct API speedup vs SDK:** `1.159 s` vs `2.567 s` (**~2.2× faster**), and fits on a 238 MB RAM speaker without Node.js (`176 MB` binary).
- **A/B on 10 tricky / ASR-typo / contextual commands:**
  - `auto:fast` (`gpt-6-luna`): **10/10** tool-call accuracy, **`1.115 s`** median latency.
  - `gpt-4.1`: **10/10** tool-call accuracy, `2.005 s` median latency.

---

## 3. Development Stage Progression (35-Query Suite)

*Note: All 35-query comparisons below measure our own iterative stages (not clean upstream `ytm-mcp`), tested via `POST http://127.0.0.1:2704/diagnostics/api/query` unless noted.*

| Stage | Condition | Target Playback Success | Negative Queries | Latency | `ytm-alice` Crashes |
| :--- | :--- | :---: | :---: | :---: | :---: |
| **Stage 1 (Cold `-query`)** | No `ytmMu` lock, no `waitForPlaying` | `21 / 33` (`63.6%`) | `2 / 2` rejected | `p50: 6,876 ms`, `p95: 24,705 ms` | Multiple (`SIGKILL`) |
| **Stage 2 (Live Daemon v1)** | `ytmMu` + `12s` timeout, `buffering` counted | `25 / 33` (`75.8%`) | `2 / 2` rejected | `p50: 3,261 ms`, `p95: 15,796 ms` | **`0`** |
| **Stage 3 (Live Daemon v2)** | `ytmMu` + `waitForPlaying` (`playing && pos > 0`) + queue fallback | **`31 / 33` (`93.9%`)** | `1 / 2` rejected *(2nd hit `QueryBusy` 4ms)* | `p50: 4,103 ms`, `p95: 18,904 ms` | **`0`** |

### Stage-by-Stage Latency Breakdown (Stage 1/2 measurements)
- `ytm-alice --json search`: `p50 = 865 ms`, `p95 = 1,114 ms`
- `rankCandidates` (Go scoring): `p50 = 1 ms`, `p95 = 6 ms`
- `ytm-alice --json play <url>`: `p50 = 923 ms`, `p95 = 1,490 ms`
- `waitForPlaying` polling overhead (`pos > 0`): `~1,000–1,500 ms`

### 6-Track Problematic Retest & 90s Continuous Playback
- **6 previously problematic tracks** (`Красная Шапочка`, `Синий трактор`, `Фиксики Помогатор`, `Linkin Park Numb`, `Кукла колдуна`, `Белый бычок`): **`6 / 6`** transitioned to `playing`/`buffering` (`2155, 2214, 2780, 3526, 4731, 11385 ms`; **`p50 = 3,153 ms`**, **`p95 = 11,385 ms`**).
- **90-second continuous playback (`Охотник`):** `t=5s` `pos=13088ms` → `t=45s` `pos=53096ms` → `t=90s` `pos=98083ms` (`status=playing`, 0 drops).

---

## 4. `v1.0.0-rc.5` / `v1.0.0-rc.6` Optimizations (2026-12-25)

Measured live on **Yandex Station Mini 2** (`aarch64`, 238 MB RAM) after adding persistent MCP stdio pooling (`QUASAR_MCP_PERSISTENT=1`), direct Unix-socket IPC (`control.sock`), zero-LLM `YTMPlayback`, artist-anchored queues, and Videos fallback search:

| Operation | Before (`rc.4` / cold CLI) | After (`rc.6`) | Notes |
| :--- | :---: | :---: | :--- |
| **Q&A with `gpt-4.1` (warm service)** | `~1.6–2.4 s` | **`0.93–1.62 s`** | Persistent MCP saves `+500–800 ms` spawn overhead per turn |
| **Pause / Stop / Resume / What's Playing (active YTM)** | `1.5–2.5 s` *(via LLM)* | **`< 0.1 s`** | Handled directly by `YTMPlayback` (`route: "playback"`) without LLM |
| **Idle Stop / Halt (timers / alarms)** | Routed to LLM | **`~0.3–0.5 s`** | Passes to native Yandex (`idle_stop_yandex`) when YTM is stopped |
| **Artist-only query (*«Ария»*, *«System of a Down»*)** | Asked clarification / wrong `"System"` | **Immediate `high` (`score 72–82`)** | Plays top hit & queues artist tracks for *"Следующая"* |
| **Next track (*«Следующая»*)** | `~5 s`, jumped to unrelated radio | **`~1.0 s` (same artist)** | Uses anchored `/tmp/ytm-mcp-queue.json` + background `prewarm_track` |
| **Rare album (*«Ария Кощея Сектор Газа»*)** | Played wrong `"Ария царевны"` | **Original 1994 track (`score 98`)** | Missing-keyword penalty + `видео ` fallback search |
| **Fresh uncached track (`ДДТ — Что такое осень`)** | `play_ms 5.1–6.4 s` | **`search 0.76 s` + `play 1.47 s`** | Measured with `control.sock` IPC + player-side persistent resolver & shared TLS pool |
| **RAM (`quasar-bridge` `VmRSS`)** | `35–39 MB` | **`34.1–35.4 MB`** | With `GOGC=50`, `GOMEMLIMIT=32MiB`, and AirPlay PCM preserved |
