# Changelog

All notable changes to **YTM MCP Smart** are documented in this file.

## [Unreleased / main]

### Added
- **Personalized Morning Show (`morning_briefing`, `morning_config`):** full-day Open-Meteo weather by explicit city (not IP), parallel RSS feeds (`news`, `science`, `tech`, `sport`, custom URLs), Wikipedia OnThisDay history, verifiable facts & wisdom, family-mode filtering, anti-repeat memory, voice configuration (`/data/opt/ytm-morning-config.json`), and TTS-synced music playback via `quasar-bridge` `RequestStat` (`OnSoundPlayerEndTime`/`OnPlayerEnd`) + adaptive fallback + instant cancel on `"Стоп"`.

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
