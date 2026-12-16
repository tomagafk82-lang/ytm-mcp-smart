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

**YTM MCP Smart** — автономный голосовой ИИ-комплект и умный поиск YouTube Music для рутованных **Яндекс Станций** (проверено на **Станции Мини 2**, `aarch64`, 238 МБ ОЗУ) без подписки и без внешнего сервера. Объединяет встроенный Go-провайдер **GitHub Copilot OAuth** внутри `quasar-bridge` (без Node.js и Copilot SDK) и умный MCP-сервер **ytm-mcp** с многофакторным ранжированием, нечётким поиском для ошибок ASR, очередью воспроизведения и проверкой реального старта звука.

---

## Ключевые улучшения

1. **Встроенный Go-провайдер GitHub Copilot OAuth (`internal/copilot`, `internal/llm/copilot.go`):**
   - Прямой инференс через `api.individual.githubcopilot.com` с OAuth Device Flow (`-copilot-auth login|status|logout`), хранением токена с правами `0600`, кэшем `/auto` `session_token` на 24 часа, постоянным HTTPS Keep-Alive, автообновлением при `401` и автоматическим fallback (`QUASAR_LLM_FALLBACK_*`) при `401`/`403`/`429`/`5xx` или обрыве сети.
2. **Умный многокандидатный `ytm-mcp` (`ytm-mcp/`):**
   - Запрашивает `ytm-alice --json search` (~25 кандидатов) и ранжирует их по совпадению названия/исполнителя, расстоянию Левенштейна (ошибки распознавания речи), типу контента (`music`, `fairy_tale`, `audiobook`), длительности и штрафует каверы/пародии/tribute/karaoke.
   - **Безопасный выбор при сомнениях:** при `medium`/`low` `confidence` воспроизведение **не запускается вслепую** — топ-5 кандидатов возвращаются модели для оценки (`track_id` или уточнение у пользователя).
   - **Проверка фактического воспроизведения (`waitForPlaying`):** опрашивает `ytm-alice status` до перехода в `status == "playing"` и `position_ms > 0` (`buffering` больше не считается успехом), автоматически переключаясь на следующего кандидата при залипании или CDN 403.
   - **Очередь и исключение отклонённых треков:** хранит очередь в `/tmp/ytm-mcp-queue.json` (для команды «следующий трек») и отклонённые треки в `/tmp/ytm-mcp-rejected.json` (`exclude_current=true` на «играет не то, включи другую»).
3. **Защита от галлюцинаций и минимальная задержка (`agent.go`):**
   - **Умный `QUASAR_FAST_TOOL_REPLY`:** пропускает 2-й раунд LLM (~1.2 с экономии) **только** при `confidence == "high"` и успешном старте трека.
   - **Защита от пустых подтверждений (`looksLikeUnbackedPlaybackClaim`):** не даёт модели сказать «Включаю», если инструмент не был вызван.
   - **Дедупликация playback-команд (6 с):** исключает повторный запуск музыки при ретраях.

---

## Сравнение со штатной сборкой (Станция Мини 2)

| Метрика | Штатная (`quasar-bridge` + `ytm-mcp`) | **YTM MCP Smart** | Разница |
| :--- | :---: | :---: | :---: |
| **Бинарник `quasar-bridge` (UPX 5.2.1 + AirPlay PCM)** | `9,480,694` Б | **`9,551,718` Б** | `+71 КБ` (AirPlay сохранён) |
| **Бинарник `ytm-mcp` (UPX 5.2.1)** | `7,733,408` Б | **`1,106,432` Б** | **-6.63 МБ (-85.7%, в ~7× меньше)** |
| **Суммарный размер на флеше** | `17,214,102` Б | **`10,658,150` Б** | **-6.56 МБ (-38.1% экономии)** |
| **Память `quasar-bridge` (`VmRSS`)** | `41,996 kB` | **`35,336 kB`** | **-6,660 kB (-15.9%)** |
| **Фактический запуск (33 целевых запроса)** | `21 / 33` (`63.6%`) | **`31 / 33` (`93.9%`)** | **+30.3 п.п.** |
| **Задержка прогретого демона (`pos>0`)** | — | **`p50: 4,103 мс` / `p95: 18,904 мс`** | `1.12 с` LLM (`auto:fast`); `p95` с учётом CDN-ретраев |
| **Падения `ytm-alice` за 40 запросов** | Несколько `SIGKILL` | **`0`** | **0 падений при сериализации** |

---

## Архитектура

```mermaid
flowchart LR
    User["Голосовая команда (Алиса)"] --> QB["quasar-bridge (Go, на колонке)"]
    QB -->|Таймеры / умный дом| Yandex["Облако Яндекса"]
    QB -->|Музыка / ИИ / пауза| Agent["Agent (дедупликация + fast reply gate)"]
    Agent -->|Кэш /auto + Keep-Alive| Copilot["GitHub Copilot OAuth API"]
    Copilot -->|401/403/429/5xx| Fallback["Резервная LLM (Gemini / OpenAI)"]
    Agent -->|stdio MCP| YTM["ytm-mcp (ранжирование + очередь + исключения)"]
    YTM -->|Сериализация + таймаут 12с| Alice["ytm-alice (v0.7.8-fork)"]
```

---

## Установка, обновление и откат

Подробные замеры по этапам см. в [docs/BENCHMARKS.md](docs/BENCHMARKS.md).

### Быстрая установка (на колонке по SSH / ADB: авто-архитектура, SHA256, автооткат)
```sh
curl -fsSL https://github.com/tomagafk82-lang/ytm-mcp-smart/releases/download/v1.0.0-rc.3/install.sh | sh
```
Либо установить **только `ytm-mcp`** без замены `quasar-bridge` (сохраняет существующий `quasar-bridge` и AirPlay):
```sh
curl -fsSL https://github.com/tomagafk82-lang/ytm-mcp-smart/releases/download/v1.0.0-rc.3/install.sh | YTM_ONLY=1 sh
```
Либо скачайте `ytm-mcp-smart-linux-arm64.tar.gz` / `armv7` из раздела [Releases](https://github.com/tomagafk82-lang/ytm-mcp-smart/releases). Релизные сборки сохраняют AirPlay PCM (`station-pcm-package`).

### Авторизация GitHub Copilot OAuth
```sh
/bkupgrade/data/opt/quasar-bridge/app/bin/quasar-bridge -config /data/opt/quasar-bridge/config.json -copilot-auth login
```

### Конфигурация `/bkupgrade/data/opt/quasar-bridge/runtime.env`
```sh
QUASAR_MODE='hybrid'
QUASAR_LLM_API='copilot'
QUASAR_LLM_BASE_URL='https://api.individual.githubcopilot.com'
QUASAR_LLM_MODEL='fast'
QUASAR_LLM_COPILOT_AUTH_FILE='/bkupgrade/data/opt/quasar-bridge/copilot_oauth.json'
QUASAR_FAST_TOOL_REPLY='1'
# Резервный провайдер (опционально)
QUASAR_LLM_FALLBACK_URL='https://generativelanguage.googleapis.com/v1beta/openai'
QUASAR_LLM_FALLBACK_MODEL='gemini-3.5-flash-lite'
QUASAR_LLM_FALLBACK_API='chat_completions'
QUASAR_LLM_FALLBACK_API_KEY='<YOUR_FALLBACK_KEY>'
```

### Обновление и откат
- **Обновление:** запустите `update.sh` (автоматически делает бэкап текущих бинарников и `runtime.env`).
- **Откат:** запустите `rollback.sh` для возврата `.bak`-версий.

---

## Известные ограничения
- **YouTube CDN `HTTP 403`:** на части треков, где `ytm-alice` переключается на запасной Music-эндпоинт с 1 МБ preview-URL, `googlevideo.com` может отдавать `HTTP 403` на чанке `1048576-2097151`. `ytm-mcp` смягчает это проверкой `playing + pos > 0` и автопереключением на следующего кандидата.
- **Условия OAuth:** прямой OAuth использует Device Flow OpenCode; для гарантированной безотказности рекомендуется задать `QUASAR_LLM_FALLBACK_*`.

## Благодарности и лицензии
- Основано на [`skrashevich/quasar-bridge`](https://github.com/skrashevich/quasar-bridge) (Apache-2.0 — см. `quasar-bridge/LICENSE`, `NOTICE`, `THIRD_PARTY_NOTICES`).
- Работает совместно с [`SPAWNRYS-ban/ytm-alice`](https://github.com/SPAWNRYS-ban/ytm-alice) и [`dimakokh/ytm-alice`](https://github.com/dimakokh/ytm-alice).
