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

**YTM MCP Smart** turns a rooted **Yandex Station** speaker into a fast, intelligent voice assistant and YouTube Music player **without a Yandex Plus subscription and without an external home server** (verified on **Yandex Station Mini 2**, `aarch64`, 238 MB RAM).

Building on [`skrashevich/quasar-bridge`](https://github.com/skrashevich/quasar-bridge) and [`SPAWNRYS-ban/ytm-alice`](https://github.com/SPAWNRYS-ban/ytm-alice), it keeps fast native utilities on Yandex, executes active playback controls locally without an LLM, and runs smart multi-candidate music/audiobook search, ASR error correction, contextual AI dialogue, and a personalized Morning Show directly on the speaker.

---

## At a Glance (Measured on Yandex Station Mini 2)

| **`< 0.1 s`** Pause / Stop | **`0.9–1.6 s`** AI Reply | **~3×** Smaller `ytm-mcp` | **`-29%`** Flash Footprint | **`0`** Player Crashes |
| :---: | :---: | :---: | :---: | :---: |
| Direct `YTMPlayback` **without LLM** | `gpt-4.1` + persistent MCP pool (`0x` quota) | `2.62 MB` vs `7.73 MB` *(UPX)* | `12.17 MB` vs `17.21 MB` *(with AirPlay PCM)* | Serialized direct `control.sock` IPC |

> **Honest Scope:** All hardware benchmarks were recorded on a **Yandex Station Mini 2** (`linux/arm64`, 238 MB RAM). **ARMv7** builds are compiled in CI and are **experimental** (untested on physical hardware). Internet access is required for YouTube Music, Yandex ASR/TTS, and Copilot; GitHub Copilot Free limits are governed by GitHub.

---

## How It Works: 3 Fast Tiers

Instead of routing every utterance through a cloud LLM, commands split cleanly across three tiers so the speaker stays as fast as stock Alice while avoiding routing collisions:

```mermaid
flowchart LR
    U["Voice Command"] --> QB["Quasar Bridge"]
    QB -->|"Timers, weather, time, volume, smart home, AirPlay"| YA["Tier 1: Native Yandex / AirPlay<br/>~0.4–0.6 s"]
    QB -->|"Pause, stop, next, now playing<br/>(only while ytm-alice is active)"| PB["Tier 2: YTMPlayback<br/>zero-LLM local control, <0.1 s"]
    QB -->|"Music, fairy tales, Q&A, context, Morning Show"| AI["Tier 3: Copilot gpt-4.1<br/>+ persistent ytm-mcp"]
    AI -->|"Unix socket control.sock"| YTM["ytm-alice"]
    PB -->|"Unix socket control.sock"| YTM
```

1. **Tier 1 — Native Yandex & AirPlay (`~0.4–0.6 s`):** weather, time, day of week, timers, alarms, volume, find-my-phone, smart home, traffic, AirPlay. When `ytm-alice` is **idle**, *"стоп"* / *"хватит"* / *"выключи"* pass straight to Yandex so ringing timers and alarms stop immediately.
2. **Tier 2 — Zero-LLM Local Playback Control (`<0.1 s`):** while `ytm-alice` is `playing`, `paused`, or `buffering`, `YTMPlayback` intercepts *"пауза"*, *"стоп"*, *"хватит"*, *"выключи"*, *"продолжи"*, *"дальше"*, *"следующая"*, *"предыдущая"*, *"сначала"*, and *"что сейчас играет"* **before the LLM** — while keeping AirPlay media controls higher priority.
3. **Tier 3 — Smart AI Brain (`gpt-4.1` + persistent `ytm-mcp`):** contextual family/kids Q&A (`0.9–1.6 s`), ASR-tolerant music & fairy-tale search, error recovery, and the personalized Morning Show.

---

## Real Voice Examples

| What You Say | Under the Hood | Result |
| :--- | :--- | :--- |
| *"Алиса, включи Арию"* | `full_artist_match` immediately scores `high`, plays a top hit, and saves an artist queue anchored by `anchor_id` | Starts **Ария — Осколок Льда** immediately (no *"which song?"* prompt) |
| *"Алиса, следующая"* | Zero-LLM `YTMPlayback` pops the next track from the anchored artist queue | Plays **Ария — Потерянный Рай** (stays on the artist before YouTube radio) |
| *"Включи соад"* / *"System of a Down"* | `gpt-4.1` expands `SOAD`, Cyrillic-only 4-letter stemmer prevents `soad`→`Soap`, `full_artist_match` beats single-word `"System"` | Plays **System Of A Down — Chop Suey!** → *"Следующая"* → **Aerials** |
| *"Включи Буланова ясный мой свет"* | Strict `yandex_smart_home` regex distinguishes song titles containing *"свет"* from room light commands | Plays **Татьяна Буланова — Ясный мой свет** (no Yandex Plus refusal) |
| *"Включи арию Кощея из сказки Сектора Газа"* | `missing_N` penalty rejects partial matches missing *"кощея"*; falls back to YouTube Music Videos search (`видео ...`) | Finds the original 1994 track *(when `ytm-alice` supports `видео `)* |
| *"Включи зима холода одинокие дома"* | `title_in_query` recognizes a multi-word song title inside a sung lyric line | Immediately plays **Андрей Губин — Зима-холода** |
| *"Включи царь солтан"* | Fixes ASR `солтан` → `Сказка о царе Салтане`, `content_type=fairy_tale` | Plays **А.С. Пушкин — Сказка о царе Салтане** (`37:40`) |
| *"Играет не то, включи другую"* | `exclude_current` (plus automatic exclusion if repeating a request matches the active track) saves ID to `/tmp/ytm-mcp-rejected.json` | Switches to a different match instead of looping the wrong track |
| *"Пауза"* / *"Что сейчас играет"* / *"Стоп"* | Active `ytm-alice` → direct `YTMPlayback` (`<0.1 s`, no LLM); idle → native Yandex (silences timers/alarms) | Instant response without cloud LLM latency |
| *"Доброе утро"* | Parallel forecast (by configured coordinates), RSS news, Wikipedia history, fact & wisdom → TTS-synced music | Personalized Morning Show with `requestTag`-correlated music start |

---

## Comparison with Upstream Repositories

| Capability | [`skrashevich/quasar-bridge`](https://github.com/skrashevich/quasar-bridge) *(v0.8.2)* | [`SPAWNRYS-ban/ytm-alice`](https://github.com/SPAWNRYS-ban/ytm-alice) *(v0.7.8)* | **YTM MCP Smart (`v1.0.0-rc.6`)** |
| :--- | :--- | :--- | :--- |
| **Role** | Alice proxy + LLM + Home Assistant + AirPlay | YouTube Music player (voice, web UI, CLI) | **Smart `ytm-mcp` + enhanced `quasar-bridge`** |
| **Track Selection** | No built-in YTM search | Plays search result #0; no ASR correction | Scores ~25 candidates (Levenshtein ASR tolerance, artist & lyric bonuses, missing-keyword & cover/karaoke penalties, confidence gating) |
| **Rare Albums & Fairy Tales** | — | Songs tab only | Automatic Videos tab fallback (`видео <query>`) + active-track auto-exclusion on retries |
| **Playback Verification** | — | Fire-and-forget start | Direct Unix-socket `control.sock` IPC (`80 ms` polling), confirms `status == "playing"`, auto-retries next candidate on stall/403 |
| **Artist Queue** | HTTP playlists only | Switches to YouTube radio | Anchored artist/search queue (`anchor_id`) + background `prewarm_track`, falling back to radio when exhausted |
| **Playback Controls (`pause/stop/next`)** | `PlaybackController` for built-in HTTP player only | `voiceLoop` IPC takeover (can race with `quasar-bridge`) | **Zero-LLM `YTMPlayback` in `Engine.Playback` (`<0.1 s`)** with AirPlay priority and idle passthrough to Yandex timers |
| **LLM & MCP Speed** | OpenAI / ChatGPT OAuth; spawns MCP per request | No LLM | Embedded Go **GitHub Copilot OAuth** (`gpt-4.1`, `0x` quota, no Node.js) + **persistent MCP stdio pool** (`-500..800 ms`) + fallback |
| **Anti-Hallucination & Spotter Guards** | Basic | — | `SpotterValidation` rejection cancel, no-lie playback claim guard, TTS markdown stripping |
| **Morning Show & Weather** | Native Yandex weather | — | `morning_briefing` / `morning_config` (explicit coordinates, parallel RSS/Wiki, family mode, `requestTag` TTS sync) + `get_weather` |
| **Flash Log Protection** | Startup rotation only *(PR #137 pending)* | — | Continuous `logguard` (`copytruncate` cap at 1 MiB in `control.sh`) |

---

## Release Contents & `ytm-alice` Compatibility

Each **YTM MCP Smart** release tarball ships two binaries plus installer scripts:
1. **`ytm-mcp`** — smart MCP server (ranking, queue, verification, Morning Show, weather). Works via standard MCP `stdio` with both our patched `quasar-bridge` and unmodified upstream `skrashevich/quasar-bridge` (`YTM_ONLY=1`).
2. **`quasar-bridge`** — `v0.8.2`-based build preserving AirPlay PCM (`station-pcm-package`), adding GitHub Copilot OAuth, zero-LLM `YTMPlayback`, persistent MCP pooling, `SpotterValidation`, TTS correlation, and `logguard`.

> **Note on `ytm-alice`:** `ytm-alice` is **not bundled** inside `ytm-mcp-smart`; install [`SPAWNRYS-ban/ytm-alice`](https://github.com/SPAWNRYS-ban/ytm-alice) (`v0.7.8`) separately. `ytm-mcp` talks directly to `/tmp/ytm-alice-run/control.sock` (with automatic `--json` CLI fallback). Optional player enhancements (`видео <query>` and `prewarm_track`) are used automatically when supported and ignored cleanly on stock `v0.7.8`.
>
> **Compatibility warning:** upstream `SPAWNRYS-ban/ytm-alice@6ac9a42` (PR #41) introduced a `voiceLoop` regression where `if !ok` unconditionally sends `cancelDialog` even when `youtube_only: false`, aborting all Alice replies. If building `ytm-alice` from post-PR #41 `main`, remove that unconditional `cancelDialog` inside `if !ok` (or use stable `v0.7.8`).

---

## Supported MCP Tools

- **`play_music`:** `query`, `track_id`, `content_type` (`auto`, `music`, `fairy_tale`, `audiobook`), `exclude_current`, `exclude_ids`.
- **`control_playback`:** `pause`, `resume`, `stop`, `next`, `previous`, `like`, `dislike`, `repeat`, `repeat-off`, `shuffle-on`, `shuffle-off`, `seek` (`seconds`).
- **`now_playing`:** active `id`, `title`, `artists`, `duration`, `position`, `status`.
- **`morning_briefing` / `morning_config`:** voice-configurable Morning Show with explicit coordinates (`/data/opt/ytm-morning-config.json`), SSRF-checked RSS feeds, and persistent anti-repeat memory (`/data/opt/ytm-morning-seen.json`).
- **`get_weather`:** current weather and full-day forecast for configured coordinates or a requested city.

---

## Installation, Configuration & Rollback

### Prerequisites
- Rooted Yandex Station speaker with ADB or SSH access.
- [`ytm-alice`](https://github.com/SPAWNRYS-ban/ytm-alice) (`v0.7.8`) installed at `/data/yam/bin/ytm-alice`.
- [`quasar-bridge`](https://github.com/skrashevich/quasar-bridge) installed at `/bkupgrade/data/opt/quasar-bridge`.

### Mode 1: Full Install (`ytm-mcp` + `quasar-bridge` with Copilot OAuth, `YTMPlayback` & AirPlay PCM)
```sh
curl -fsSL https://github.com/tomagafk82-lang/ytm-mcp-smart/releases/download/v1.0.0-rc.6/install.sh | sh
```
*(Auto-detects `arm64`/`armv7`, checks >= 12 MB free flash, verifies `SHA256SUMS`, creates backups, runs `-check-config` + healthcheck, and auto-rolls back on failure.)*

### Mode 2: Standalone `ytm-mcp` Only (Keep Existing `quasar-bridge`)
```sh
curl -fsSL https://github.com/tomagafk82-lang/ytm-mcp-smart/releases/download/v1.0.0-rc.6/install.sh | YTM_ONLY=1 sh
```

### Copilot OAuth & `runtime.env` (Full Mode)
```sh
/bkupgrade/data/opt/quasar-bridge/app/bin/quasar-bridge -config /data/opt/quasar-bridge/config.json -copilot-auth login
```
`/bkupgrade/data/opt/quasar-bridge/runtime.env` (`chmod 600`):
```sh
QUASAR_MODE='hybrid'
QUASAR_LLM_API='copilot'
QUASAR_LLM_BASE_URL='https://api.individual.githubcopilot.com'
QUASAR_LLM_MODEL='gpt-4.1'
QUASAR_LLM_COPILOT_AUTH_FILE='/bkupgrade/data/opt/quasar-bridge/copilot_oauth.json'
QUASAR_FAST_TOOL_REPLY='1'
QUASAR_MCP_PERSISTENT='1'
GOGC='50'
GOMEMLIMIT='32MiB'
# Recommended fallback provider (on 401/403/429/5xx)
QUASAR_LLM_FALLBACK_URL='https://generativelanguage.googleapis.com/v1beta/openai'
QUASAR_LLM_FALLBACK_MODEL='gemini-3.5-flash-lite'
QUASAR_LLM_FALLBACK_API='chat_completions'
QUASAR_LLM_FALLBACK_API_KEY='<YOUR_FALLBACK_KEY>'
```

### Recommended Routing Rules (`config.json`)
To keep song titles containing smart-home words (*"свет"*, *"шторм"*, *"лампа"*) from triggering smart-home rules, and let idle *"стоп"* silence Yandex timers:
- `idle_stop_yandex` → `yandex` (catches *стоп/пауза/хватит/выключи/тихо* **only when `ytm-alice` is idle**; active playback is intercepted earlier by `YTMPlayback`).
- `yandex_smart_home` → strict regex `^(?:алиса )?(?:включи|выключи|открой|закрой|погаси|зажги) (?:весь |всю |все )?(?:свет|лампу|люстру|розетку|телевизор|кондиционер|увлажнитель|пылесос|чайник|шторы)(?: (?:в|на|во) .*)?$` → `yandex`.
- `music_playback_llm` → `llm` (placed before `yandex_utilities`).
- `yandex_utilities` → `yandex` (weather, time, day of week, volume, mute, traffic, FX rates, timers, find-my-phone).

### Update & Rollback
- **Update:** `update.sh` (fetches the latest tag via GitHub API and runs `install.sh`).
- **Rollback:** `rollback.sh` (restores `.bak` binaries and `runtime.env.bak`, restarts `S96quasar-bridge`).

---

## Performance, Reliability & FAQ

Full benchmark tables, `Copilot OAuth` vs `SDK` timings, and memory breakdown are documented in [docs/BENCHMARKS.md](docs/BENCHMARKS.md).

- **No `curl`/`wget` on speaker:** download `ytm-mcp-smart-linux-arm64.tar.gz` and `SHA256SUMS` on a PC, push to `/tmp/` over ADB/SCP, verify `sha256sum`, and unpack with `gzip -dc ytm-mcp-smart-linux-arm64.tar.gz | tar -xf -` (BusyBox `tar` lacks `-z`).
- **`-check-config` fails with `hybrid mode requires LLM URL and model`:** source `runtime.env` first (`set -a; . /bkupgrade/data/opt/quasar-bridge/runtime.env; set +a`). `install.sh` does this automatically.
- **Logs:** `tail -n 50 /bkupgrade/data/opt/quasar-bridge/service.log` (auto-rotated at 1 MiB by `logguard`) and `tail -n 30 /tmp/ytm-mcp.log` (rotated at 256 KB).
- **Reboot persistence:** `S96quasar-bridge` auto-starts on boot; `copilot_oauth.json`, `runtime.env`, and Morning Show config/seen history persist on flash (`/bkupgrade` / `/data/opt`). `/tmp/ytm-mcp-queue.json` and `/tmp/ytm-mcp-rejected.json` live in `tmpfs` and clear on reboot.

## Credits & Licenses
- Licensed under **Apache-2.0** ([LICENSE](LICENSE)).
- Built on [`skrashevich/quasar-bridge`](https://github.com/skrashevich/quasar-bridge) (Apache-2.0; `NOTICE` and `THIRD_PARTY_NOTICES` preserved) and designed for [`SPAWNRYS-ban/ytm-alice`](https://github.com/SPAWNRYS-ban/ytm-alice) / [`dimakokh/ytm-alice`](https://github.com/dimakokh/ytm-alice).
