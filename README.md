<p align="center">
  <img src="assets/logo.svg" alt="ytm-mcp-smart logo" width="600"/>
</p>

<p align="center">
  <a href="README.md">English</a> | <a href="README.ru.md">Русский</a>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/platform-linux%2Farm64%20%7C%20armv7-blue" alt="Platform"/>
  <img src="https://img.shields.io/badge/Go-1.27-00ADD8?logo=go" alt="Go"/>
  <img src="https://img.shields.io/badge/LLM-GitHub%20Copilot%20OAuth-818cf8" alt="GitHub Copilot"/>
  <img src="https://img.shields.io/badge/Music-Smart%20YouTube%20Music%20MCP-ff0000" alt="YouTube Music"/>
  <img src="https://img.shields.io/badge/license-Apache--2.0-green" alt="License"/>
</p>

**YTM MCP Smart** is a standalone, zero-subscription voice AI & smart music kit for rooted **Yandex Station** speakers (tested on **Yandex Station Mini 2**, `aarch64`, 238 MB RAM). It embeds a native Go **GitHub Copilot OAuth** provider directly inside `quasar-bridge` (no Node.js, no Copilot SDK, no external proxy server) paired with **ytm-mcp**, a multi-candidate YouTube Music MCP server with ASR fuzzy matching, playback verification, and queue management.

---

## Key Innovations

1. **Native Go GitHub Copilot OAuth Provider (`internal/copilot`, `internal/llm/copilot.go`):**
   - Direct API inference against `api.individual.githubcopilot.com` with OAuth Device Flow (`-copilot-auth login|status|logout`), persistent `0600` token storage, 24-hour `/auto` `session_token` caching, persistent HTTPS Keep-Alive, automatic `401` session refresh, and seamless fallback (`QUASAR_LLM_FALLBACK_*`) on `401`/`403`/`429`/`5xx` or network loss.
2. **Smart Multi-Candidate `ytm-mcp` (`ytm-mcp/`):**
   - Queries `ytm-alice --json search` (~25 candidates) and scores every candidate by title/artist coverage, Levenshtein fuzzy matching for ASR typos, content type (`music`, `fairy_tale`, `audiobook`), duration suitability, and penalties for covers/parodies/tributes/karaoke.
   - **Confidence-gated playback:** `medium`/`low` confidence results **never** start playing blindly—candidates are returned to the LLM for evaluation (`track_id` selection or user clarification).
   - **Real playback verification (`waitForPlaying`):** polls `ytm-alice status` until `status == "playing"` and `position_ms > 0`, automatically falling back to the next ranked candidate if a track stalls in `buffering` or hits a YouTube CDN error.
   - **Persistent queue & rejection cache:** maintains `/tmp/ytm-mcp-queue.json` for `"next track"` and `/tmp/ytm-mcp-rejected.json` (`exclude_current=true`) when the user says *"wrong track, play another"*.
3. **Hallucination Guard & Low-Latency `agent.go`:**
   - **Confidence-gated `QUASAR_FAST_TOOL_REPLY`:** skips the 2nd LLM roundtrip (~1.2s saved) **only** when `confidence == "high"` and playback succeeded.
   - **Anti-hallucination guard (`looksLikeUnbackedPlaybackClaim`):** blocks the LLM from saying *"Playing..."* without actually calling `play_music`.
   - **6-second playback deduplication:** prevents duplicate tool execution on retries or provider switches.

---

## Benchmarks & Resource Footprint (Yandex Station Mini 2)

| Metric | Stock (`quasar-bridge` + `ytm-mcp`) | **YTM MCP Smart** | Delta |
| :--- | :---: | :---: | :---: |
| **`quasar-bridge` binary (UPX 5.2.1 + AirPlay PCM)** | `9,480,694` B | **`9,551,718` B** | `+71 KB` (AirPlay preserved) |
| **`ytm-mcp` binary (UPX 5.2.1)** | `7,733,408` B | **`1,106,432` B** | **-6.63 MB (-85.7%, ~7× smaller)** |
| **Combined flash footprint** | `17,214,102` B | **`10,658,150` B** | **-6.56 MB (-38.1% saved)** |
| **`quasar-bridge` RAM (`VmRSS`)** | `41,996 kB` | **`35,336 kB`** | **-6,660 kB (-15.9%)** |
| **Verified real playback (33 target queries)** | `21 / 33` (`63.6%`) | **`31 / 33` (`93.9%`)** | **+30.3 pp** |
| **Live daemon latency (verified `pos>0`)** | — | **`p50: 4,103 ms` / `p95: 18,904 ms`** | `1.12 s` LLM (`auto:fast`); `p95` includes CDN retries |
| **`ytm-alice` daemon crashes (40-query run)** | Multiple `SIGKILL` | **`0`** | **0 crashes under serialized execution** |

---

## Architecture

```mermaid
flowchart LR
    User["Voice Command (Alice)"] --> QB["quasar-bridge (Go, on-device)"]
    QB -->|Route: timers/smart home| Yandex["Yandex Cloud"]
    QB -->|Route: music/AI/playback| Agent["Agent (dedup + fast reply gate)"]
    Agent -->|Cached /auto + Keep-Alive| Copilot["GitHub Copilot OAuth API"]
    Copilot -->|401/403/429/5xx| Fallback["Fallback LLM (Gemini / OpenAI)"]
    Agent -->|stdio MCP| YTM["ytm-mcp (ranker + queue + exclusion)"]
    YTM -->|Serialized + 12s timeout| Alice["ytm-alice (v0.7.8-fork)"]
```

---

## Installation, Update & Rollback

See [docs/BENCHMARKS.md](docs/BENCHMARKS.md) for full stage-by-stage measurements.

### Quick Install (on speaker via SSH / ADB, auto-arch + SHA256 + auto-rollback)
```sh
curl -fsSL https://github.com/tomagafk82-lang/ytm-mcp-smart/releases/download/v1.0.0-rc.3/install.sh | sh
```
Or install **only `ytm-mcp`** without replacing `quasar-bridge` (preserves your existing `quasar-bridge` & AirPlay setup):
```sh
curl -fsSL https://github.com/tomagafk82-lang/ytm-mcp-smart/releases/download/v1.0.0-rc.3/install.sh | YTM_ONLY=1 sh
```
Or download `ytm-mcp-smart-linux-arm64.tar.gz` / `armv7` from [Releases](https://github.com/tomagafk82-lang/ytm-mcp-smart/releases). Release builds embed AirPlay PCM via `station-pcm-package`.

### Authenticate GitHub Copilot OAuth
```sh
/bkupgrade/data/opt/quasar-bridge/app/bin/quasar-bridge -config /data/opt/quasar-bridge/config.json -copilot-auth login
```

### Configure `/bkupgrade/data/opt/quasar-bridge/runtime.env`
```sh
QUASAR_MODE='hybrid'
QUASAR_LLM_API='copilot'
QUASAR_LLM_BASE_URL='https://api.individual.githubcopilot.com'
QUASAR_LLM_MODEL='fast'
QUASAR_LLM_COPILOT_AUTH_FILE='/bkupgrade/data/opt/quasar-bridge/copilot_oauth.json'
QUASAR_FAST_TOOL_REPLY='1'
# Optional fallback provider
QUASAR_LLM_FALLBACK_URL='https://generativelanguage.googleapis.com/v1beta/openai'
QUASAR_LLM_FALLBACK_MODEL='gemini-3.5-flash-lite'
QUASAR_LLM_FALLBACK_API='chat_completions'
QUASAR_LLM_FALLBACK_API_KEY='<YOUR_FALLBACK_KEY>'
```

### Update & Rollback
- **Update:** run `update.sh` (automatically backs up existing binaries and `runtime.env`).
- **Rollback:** run `rollback.sh` to restore `.bak` binaries and `runtime.env.bak`.

---

## Known Limitations
- **YouTube CDN `HTTP 403` on some tracks:** When `ytm-alice` falls back to a 1 MiB preview URL on certain age/region-restricted tracks, `googlevideo.com` may return `HTTP 403` at chunk `1048576-2097151`. `ytm-mcp` mitigates this by verifying `status == "playing" && position_ms > 0` and switching to the next ranked candidate.
- **Copilot OAuth Terms:** Direct third-party OAuth usage relies on OpenCode's Device Flow client ID; configure `QUASAR_LLM_FALLBACK_*` for uninterrupted fallback if GitHub changes endpoint policies.

## Credits & Licenses
- Built on top of [`skrashevich/quasar-bridge`](https://github.com/skrashevich/quasar-bridge) (Apache-2.0 — see `quasar-bridge/LICENSE`, `NOTICE`, `THIRD_PARTY_NOTICES`).
- Integrates with [`SPAWNRYS-ban/ytm-alice`](https://github.com/SPAWNRYS-ban/ytm-alice) & [`dimakokh/ytm-alice`](https://github.com/dimakokh/ytm-alice).
