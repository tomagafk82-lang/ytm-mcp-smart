# Changelog

All notable changes to **YTM MCP Smart** are documented in this file.

## [v1.0.0-rc.5] - 2026-12-25 (Pre-release)

### Fixed & Improved (Based on 8-Day Production Log Audit)
- **Eliminated False Wake-Word Activations (`quasar-bridge/internal/bridge/native.go`):** handle Yandex `SpotterValidation` (`SpottingRejected` & `CanceledCauseOfMultiactivation`) to immediately cancel requests when the user did not actually call "Алиса".
- **Persistent MCP Stdio Pool (`quasar-bridge/internal/assistant/mcp.go`):** opt-in via `QUASAR_MCP_PERSISTENT=1` — keeps `ytm-mcp` warm between requests with automatic reconnect on EOF/error, eliminating `+500–800 ms` per-turn UPX decompression & spawn overhead.
- **No-Lie Playback Guard (`quasar-bridge/internal/assistant/agent.go`):** track confirmed `playing`/`ok` playback tool status so the LLM cannot claim *"Включаю..."* when `play_music` returned `needs_confirmation`, `not_found`, or `error`.
- **Lyric-Line Music Ranking (`ytm-mcp/scoring.go`):** add `title_in_query` bonus when a lyric query contains the exact track title (e.g. *"зима холода одинокие дома"* -> *"Зима-холода"* hits `high` confidence immediately).
- **Standalone Weather Tool (`ytm-mcp/morning.go`, `main.go`):** added `get_weather` MCP tool so weather questions routed to LLM also return accurate local forecasts.
- **Clean TTS Speech (`quasar-bridge/internal/bridge/speech_text.go`):** strip residual markdown (`**`, `__`, `` ` ``) and malformed `<[...]>` markup before sending text to Yandex TTS.
- **Recommended Model & Player:** recommend direct `gpt-4.1` on Copilot Free (`0x` quota cost, ~1.6s latency, significantly higher Russian grammar/dialogue quality than `auto:fast`/`mai-code-2-flash`) and `SPAWNRYS-ban/ytm-alice` with PR #41 (`6ac9a42`, VISIONOS stream + 8-digit STS fix for YouTube CDN HTTP 403).

## [v1.0.0-rc.4] - 2026-12-17 (Pre-release)

### Added & Fixed
- **Personalized Morning Show (`morning_briefing`, `morning_config`):**
  - Explicit coordinates (`lat`, `lon`, `timezone`) in local `/data/opt/ytm-morning-config.json` (no IP geolocation, no private coordinates in public code).
  - Fixed negative temperature rounding (`math.Round`), freezing rain (`ледяной дождь`), HTTP status checks, and 24h precipitation max.
  - Reliable RSS feeds (`TASS`, `Lenta`, `Habr`, `Lenta Sport`) with `<pubDate>` 48h freshness filter, HTML-stripped `<description>` summaries, SSRF URL validation, 5-feed limit, and persistent `/data/opt/ytm-morning-seen.json` marked only after successful briefing assembly.
  - Wikipedia *On This Day* & *Did You Know?* (`1 MiB` response limit) + 16-fact / 16-wisdom curated fallback banks + stronger family-mode filter.
  - Strict TTS `requestTag` correlation in `quasar-bridge` (`native.go` -> `agent.go` -> `NotifyTTSFinished`) + adaptive fallback + instant `"Стоп"` cancellation + music launch via `ytm-mcp` (`play_music(track_id=...)`).
  - Log rotation for `/tmp/ytm-mcp.log` at 256 KB.

## [v1.0.0-rc.3] - 2026-12-16 (Pre-release)

### Fixed & Improved
- `scripts/install.sh`: BusyBox-compatible `gzip -dc | tar -xf -` extraction and sourcing `runtime.env` before `-check-config`.
- `.github/workflows/release.yml`: upgraded to `actions/checkout@v5`, `actions/setup-go@v6` (`cache-dependency-path: quasar-bridge/go.sum`), Node.js 24 runner mode, and `gh release create` (eliminating CI deprecation/cache warnings).
- Added [docs/BENCHMARKS.md](docs/BENCHMARKS.md) and recalculated resource savings with AirPlay PCM enabled (`-38.1%` combined binary size, `-15.9%` `VmRSS`).

## [v1.0.0-rc.2] - 2026-12-16 (Pre-release)

### Upstream Base
- `skrashevich/quasar-bridge`: based on `v0.8.2` (`main` branch) with Apache-2.0, `NOTICE`, `THIRD_PARTY_NOTICES`, and `station-airplay` PCM embedding preserved.
- Designed to work with `SPAWNRYS-ban/ytm-alice` `v0.7.8` and `dimakokh/ytm-alice` `v0.7.8-fork`.

### Added
- **Smart `ytm-mcp` (`ytm-mcp/`):** multi-candidate search via `ytm-alice --json search`, Levenshtein fuzzy matching for ASR errors, content-type & duration scoring, penalties for covers/parodies/tributes/karaoke, confidence gating (`medium`/`low` returns candidates for LLM evaluation without blind playback), strict `waitForPlaying` (`status == "playing" && position_ms > 0`), persistent queue (`/tmp/ytm-mcp-queue.json`), rejection cache (`/tmp/ytm-mcp-rejected.json`), serialized `ytm-alice` execution (`ytmMu` + 12s timeout), and full `control_playback` actions (`pause`, `resume`, `stop`, `next`, `previous`, `like`, `dislike`, `repeat`, `repeat-off`, `shuffle-on`, `shuffle-off`, `seek`).
- **Native Go GitHub Copilot OAuth Provider (`quasar-bridge/internal/copilot`, `internal/llm/copilot.go`):** Device Flow (`-copilot-auth login|status|logout`), 24h `/auto` `session_token` cache, HTTPS Keep-Alive, `401` refresh retry, `401`/`403`/`429`/`5xx`/offline fallback (`QUASAR_LLM_FALLBACK_*`).
- **Assistant Safeguards (`quasar-bridge/internal/assistant/agent.go`):** confidence-gated `QUASAR_FAST_TOOL_REPLY`, unbacked playback claim guard (`looksLikeUnbackedPlaybackClaim`), and 6-second playback deduplication.
- **Installer & Ops (`scripts/`):** `install.sh` (auto-arch, SHA256 verification, free space check, `--ytm-only` standalone mode, health check + automatic rollback), `update.sh` (latest compatible release lookup), `rollback.sh`.

### Fixed
- Restored `quasar-bridge/internal/chatgpt/oauth.go`, `oauth_test.go`, and `runtime.env.example` omitted from initial upload.
- Preserved AirPlay PCM embedding via `station-pcm-package -upx` in CI & release builds.
