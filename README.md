<p align="center">
  <img src="assets/logo.svg" alt="YTM MCP Smart logo" width="600"/>
</p>

<p align="center">
  <a href="README.md">English</a> | <a href="README.ru.md">Русский</a>
</p>

<p align="center">
  <a href="https://github.com/tomagafk82-lang/ytm-mcp-smart/actions/workflows/release.yml"><img src="https://img.shields.io/github/actions/workflow/status/tomagafk82-lang/ytm-mcp-smart/release.yml?branch=main&label=CI" alt="CI"/></a>
  <a href="https://github.com/tomagafk82-lang/ytm-mcp-smart/releases"><img src="https://img.shields.io/github/v/release/tomagafk82-lang/ytm-mcp-smart?include_prereleases&label=release" alt="Release"/></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/tomagafk82-lang/ytm-mcp-smart" alt="License"/></a>
  <img src="https://img.shields.io/badge/platform-arm64%20%7C%20armv7%20(exp)-blue" alt="Platform"/>
  <img src="https://img.shields.io/github/repo-size/tomagafk82-lang/ytm-mcp-smart" alt="Repo Size"/>
</p>

**YTM MCP Smart** upgrades voice music search and AI assistance on rooted **Yandex Station** speakers (tested on **Yandex Station Mini 2**, `aarch64`, 238 MB RAM) — **no Yandex Plus subscription and no external home server required**.

Instead of blindly playing the first YouTube search result (often a remix, karaoke, game stream, or wrong fairy tale), **ytm-mcp-smart** evaluates ~25 candidates, fixes speech-recognition (ASR) typos, verifies that audio actually starts playing (`status == "playing" && position_ms > 0`), and manages a real playback queue. As a bonus, our patched `quasar-bridge` embeds a fast, native Go **GitHub Copilot OAuth** provider (`~1.12 s` median LLM latency, no Node.js).

---

## At a Glance (Measured on Yandex Station Mini 2)

| **-29.3%** Binary Footprint | **~3×** Smaller `ytm-mcp` | **-6.7..16.5%** RAM Usage | **93.9%** Verified Playback | **0** Player Crashes |
| :---: | :---: | :---: | :---: | :---: |
| `12.17 MB` vs `17.21 MB` *(with AirPlay PCM)* | `2.62 MB` vs `7.73 MB` *(UPX 5.2.1)* | `35,072–39,168 kB` vs `41,996 kB` `VmRSS` | `31 / 33` live queries (`playing` + `pos > 0`) | Across 40-query live + stress run |

> **Honest Scope:** Measurements are from our own Yandex Station Mini 2 (`linux/arm64`). **ARMv7** builds are compiled in CI and are **experimental** (untested on hardware). Internet access is required for YouTube Music, Yandex ASR/TTS, and Copilot; GitHub Copilot Free availability and limits are governed by GitHub.

---

## Real Voice Examples

| What You Say | What Happens Under the Hood | Actual Result |
| :--- | :--- | :--- |
| *"Алиса, поставь лекин парк нам"* | Copilot fixes ASR typo → `Linkin Park`; `ytm-mcp` ranks candidates & excludes covers/karaoke | Plays **Linkin Park — Numb** (or asks clarification on ambiguous hits) |
| *"Включи царь солтан"* | ASR typo `солтан` → `Сказка о царе Салтане`, `content_type=fairy_tale` | Plays **А.С. Пушкин — Сказка о царе Салтане** (`37:40`) |
| *"Поставь би два полковнику"* | Expands `би два` → `Би-2 Полковнику никто не пишет` | Plays **Би-2 — Полковнику никто не пишет** |
| *"Включи сказку про белого бычка"* | Rejects 16s TikToks & 68m game streams; if track #1 stalls in `buffering`, auto-switches to #2 | Plays **Бычок-соломенничек** (`pos > 0` verified) |
| *"Играет не то, включи другую"* | `exclude_current=true` adds active track ID to `/tmp/ytm-mcp-rejected.json` & picks next best match | Switches to another version / track |
| *"Поставь на паузу"* / *"Что сейчас играет"* / *"Следующий трек"* | `speaker_playback` routes locally to `ytm-mcp` (`control_playback` / `now_playing` / `/tmp/ytm-mcp-queue.json`) | Pauses, reports active track, or pops next track from queue |

---

## Comparison with Original Components

| Feature | Original `ytm-mcp` + Stock `quasar-bridge` | **YTM MCP Smart (`v1.0.0-rc.3`)** |
| :--- | :--- | :--- |
| **Track Selection** | Plays search index #0 blindly | Scores ~25 candidates by title, artist, Levenshtein ASR distance, duration & content type |
| **Cover / Parody Filtering** | None (often plays karaoke, slowed, remixes, streams) | Penalizes `tribute`, `instrumental`, `karaoke`, `cover`, `slowed`, `remix` unless requested |
| **Doubtful Matches** | Starts playing anyway | `medium`/`low` confidence returns top-5 candidates to LLM **without** starting playback |
| **Playback Verification** | Treats command exit as success | Polls `ytm-alice` for `status == "playing" && position_ms > 0`; auto-retries next candidate on stall/403 |
| **Player Stability** | Concurrent calls could stall/restart `ytm-alice` | Serialized via `ytmMu` mutex + `12s` timeout + auto-retry (`0` crashes in 40-query test) |
| **Queue & Rejection Memory** | Single-track queue on URL play | Persistent `/tmp/ytm-mcp-queue.json` (`next`) & `/tmp/ytm-mcp-rejected.json` *(note: `/tmp` clears on reboot)* |
| **LLM Backend** | External API key / ChatGPT / heavy Node SDK (`176 MB`) | Built-in Go **GitHub Copilot OAuth** (`auto:fast` `1.12–1.16 s` median, `0.0%` quota in 20× test) + automatic fallback |
| **AirPlay & Native Alice** | Supported | **Preserved** (`station-pcm-package` embedded; timers, weather, smart home stay on Yandex) |

---

## Supported Commands & Compatibility

- **Music & Audiobooks (`play_music`):** `query`, `track_id`, `content_type` (`auto`, `music`, `fairy_tale`, `audiobook`), `exclude_current`, `exclude_ids`.
- **Playback Control (`control_playback`):** `pause`, `resume`, `stop`, `next`, `previous`, `like`, `dislike`, `repeat`, `repeat-off`, `shuffle-on`, `shuffle-off`, `seek` (`seconds`).
- **Status (`now_playing`):** returns current `id`, `title`, `artists`, `duration`, `position`, and `status`.
- **Personalized Morning Show (`morning_briefing`, `morning_config`):** say *"Доброе утро"* for full-day weather (by explicitly configured city or coordinates, not IP), parallel RSS news (`news`, `science`, `tech`, `sport`, plus custom RSS URLs with SSRF validation), Wikipedia *On This Day* history, verifiable facts & wisdom, family-mode filtering, persistent anti-repeat memory (`/data/opt/ytm-morning-seen.json`), and TTS-synced music playback via `ytm-mcp` (strictly correlated by `requestTag` on native `RequestStat` `finished_reported`, canceled immediately by *"Стоп"*). Voice-configurable via *"Настрой утреннее шоу: город Казань, темы наука и спорт"*.
- **Compatibility:** `ytm-mcp` speaks standard MCP over `stdio` and works **both** with our patched `quasar-bridge` **and** with the unmodified upstream [`skrashevich/quasar-bridge`](https://github.com/skrashevich/quasar-bridge) (`--ytm-only` mode).

### Prerequisites
- A rooted Yandex Station speaker with ADB/SSH access.
- Installed [`ytm-alice`](https://github.com/SPAWNRYS-ban/ytm-alice) (`v0.7.8` or [`dimakokh/ytm-alice v0.7.8-fork`](https://github.com/dimakokh/ytm-alice/releases/tag/v0.7.8-fork)) at `/data/yam/bin/ytm-alice`.
- Installed [`quasar-bridge`](https://github.com/skrashevich/quasar-bridge) at `/bkupgrade/data/opt/quasar-bridge`.

---

## Installation, Update & Rollback

### Mode 1: Full Install (`ytm-mcp` + `quasar-bridge` with Copilot OAuth & AirPlay PCM)
```sh
curl -fsSL https://github.com/tomagafk82-lang/ytm-mcp-smart/releases/download/v1.0.0-rc.5/install.sh | sh
```
*(Automatically detects `arm64`/`armv7`, checks >=12 MB free space, verifies `SHA256SUMS`, backs up existing binaries, runs `-check-config` + healthcheck, and auto-rolls back on failure.)*

### Mode 2: Standalone `ytm-mcp` Only (Keep Existing `quasar-bridge`)
```sh
curl -fsSL https://github.com/tomagafk82-lang/ytm-mcp-smart/releases/download/v1.0.0-rc.5/install.sh | YTM_ONLY=1 sh
```

### Copilot OAuth Setup (Full Mode)
```sh
/bkupgrade/data/opt/quasar-bridge/app/bin/quasar-bridge -config /data/opt/quasar-bridge/config.json -copilot-auth login
```
Configure `/bkupgrade/data/opt/quasar-bridge/runtime.env` (`0600`):
```sh
QUASAR_MODE='hybrid'
QUASAR_LLM_API='copilot'
QUASAR_LLM_BASE_URL='https://api.individual.githubcopilot.com'
QUASAR_LLM_MODEL='gpt-4.1'
QUASAR_LLM_COPILOT_AUTH_FILE='/bkupgrade/data/opt/quasar-bridge/copilot_oauth.json'
QUASAR_FAST_TOOL_REPLY='1'
QUASAR_MCP_PERSISTENT='1'
# Recommended fallback provider
QUASAR_LLM_FALLBACK_URL='https://generativelanguage.googleapis.com/v1beta/openai'
QUASAR_LLM_FALLBACK_MODEL='gemini-3.5-flash-lite'
QUASAR_LLM_FALLBACK_API='chat_completions'
QUASAR_LLM_FALLBACK_API_KEY='<YOUR_FALLBACK_KEY>'
```

### Update & Rollback
- **Update to latest release:** `update.sh` (resolves latest tag via GitHub API and runs `install.sh` with backups).
- **Manual rollback:** `rollback.sh` (restores `.bak` binaries and `runtime.env.bak`, restarts `S96quasar-bridge`).

---

## Reliability & Operations
- **Reboot persistence:** `S96quasar-bridge` auto-starts on boot; `copilot_oauth.json` and `runtime.env` persist on `/bkupgrade` with `0600` permissions (never logged). Note: `/tmp/ytm-mcp-queue.json` and `/tmp/ytm-mcp-rejected.json` live in `tmpfs` and clear on reboot.
- **Copilot Free & Latency:** In 20× Keep-Alive benchmarks, direct Copilot OAuth `auto:fast` achieved **`1.159 s`** median tool-call latency (`2.2×` faster than `2.567 s` via Node SDK) with `0.0%` `chat` quota consumed (`199/200` remaining). Automatic fallback triggers on `401`/`403`/`429`/`5xx` or network loss.
- **Live Daemon Performance:** `p50 = 4,103 ms` (`p95 = 18,904 ms` when retrying CDN-403 tracks) across 35 live queries; `93.9%` (`31/33`) verified playback (`playing` + `pos > 0`). Full breakdown in [docs/BENCHMARKS.md](docs/BENCHMARKS.md).

---

## FAQ & Troubleshooting
- **Q: Speaker has no `curl` or `wget` for `install.sh`.**
  Download `ytm-mcp-smart-linux-arm64.tar.gz` and `SHA256SUMS` on your PC, push to `/tmp/` via ADB/SCP, verify `sha256sum`, and unpack with `gzip -dc ytm-mcp-smart-linux-arm64.tar.gz | tar -xf -` (BusyBox `tar` does not support `-z`).
- **Q: `quasar-bridge -check-config` fails with `hybrid mode requires LLM URL and model`.**
  `runtime.env` must be sourced first (`set -a; . /bkupgrade/data/opt/quasar-bridge/runtime.env; set +a`). `install.sh` does this automatically in a subshell.
- **Q: A track says "couldn't start" or stalls in `buffering`.**
  YouTube CDN occasionally returns `HTTP 403` at chunk `1048576-2097151` on age/region-restricted preview URLs. `ytm-mcp` detects `pos == 0` and automatically tries the next ranked candidate, or you can say *"включи другую"*.
- **Q: How do I check logs?**
  `tail -n 50 /bkupgrade/data/opt/quasar-bridge/service.log` (rotated at 1 MB) and `tail -n 30 /tmp/ytm-mcp.log`.

## Credits & Licenses
- Root project licensed under **Apache-2.0** ([LICENSE](LICENSE)).
- Built on [`skrashevich/quasar-bridge`](https://github.com/skrashevich/quasar-bridge) (Apache-2.0, `NOTICE`, `THIRD_PARTY_NOTICES` preserved) and [`SPAWNRYS-ban/ytm-alice`](https://github.com/SPAWNRYS-ban/ytm-alice) / [`dimakokh/ytm-alice`](https://github.com/dimakokh/ytm-alice).
