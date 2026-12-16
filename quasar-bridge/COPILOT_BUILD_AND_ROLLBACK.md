# GitHub Copilot Native Provider for `quasar-bridge`

Встроенная поддержка прямого OAuth API GitHub Copilot (`api.individual.githubcopilot.com`) без Node.js и Copilot SDK, с кэшированием `/auto` (`session_token` на 24ч), Keep-Alive, дедупликацией музыкальных команд, пропуском 2-го раунда LLM для простых команд и автоматическим fallback на резервного провайдера.

## Изменённые/добавленные файлы
- `internal/copilot/store.go` — загрузка/сохранение `copilot_oauth.json` (`0600`) и OAuth Device Flow (`-copilot-auth login|status|logout`).
- `internal/llm/copilot.go` — клиент Copilot (`/auto` + `/responses` SSE и `/chat/completions`), кэш `session_token`, Keep-Alive, ретрай при `401`, обработка `401`/`403`/`429`/`5xx`.
- `internal/llm/client.go` — поддержка `API: "copilot"` и `Fallback *Client`.
- `internal/llm/copilot_test.go` — unit-тесты кэша `/auto`, ретрая `401`, fallback при `401`/`403`/`429`/`5xx`/offline и проверки отсутствия утечки токена.
- `internal/assistant/agent.go`, `internal/assistant/dedup_test.go` — пропуск 2-го раунда LLM (`QUASAR_FAST_TOOL_REPLY=1`) и 6-секундная дедупликация повторных playback-команд.
- `cmd/quasar-bridge/config.go`, `cmd/quasar-bridge/chatgpt.go`, `cmd/quasar-bridge/main.go` — конфигурация `copilot`, `QUASAR_LLM_FALLBACK_*` и флаг `-copilot-auth`.

## Сборка для Станции Мини 2 (`linux/arm64`)
Параметры идентичны релизной сборке `scripts/build-speaker-package.py` + `UPX 5.2.1`:

```bash
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o quasar-bridge ./cmd/quasar-bridge
upx -6 --no-lzma quasar-bridge
```

Проверка unit-тестов:
```bash
go test ./internal/llm/... ./internal/assistant/...
```

## Настройка на колонке (`/bkupgrade/data/opt/quasar-bridge/runtime.env`)
```sh
QUASAR_MODE='hybrid'
QUASAR_LLM_API='copilot'
QUASAR_LLM_BASE_URL='https://api.individual.githubcopilot.com'
QUASAR_LLM_MODEL='fast'
QUASAR_LLM_COPILOT_AUTH_FILE='/bkupgrade/data/opt/quasar-bridge/copilot_oauth.json'
QUASAR_FAST_TOOL_REPLY='1'
QUASAR_LLM_FALLBACK_URL='https://generativelanguage.googleapis.com/v1beta/openai'
QUASAR_LLM_FALLBACK_MODEL='gemini-3.5-flash-lite'
QUASAR_LLM_FALLBACK_API='chat_completions'
QUASAR_LLM_FALLBACK_API_KEY='<GEMINI_KEY>'
```

Авторизация / переавторизация на колонке:
```sh
/bkupgrade/data/opt/quasar-bridge/app/bin/quasar-bridge -config /data/opt/quasar-bridge/config.json -copilot-auth login
```

## Откат на штатную конфигурацию
1. На колонке (через ADB/SSH):
   ```sh
   /etc/init.d/S96quasar-bridge stop
   cp -f /bkupgrade/data/opt/quasar-bridge/runtime.env.gemini.bak /bkupgrade/data/opt/quasar-bridge/runtime.env
   # При необходимости вернуть штатный бинарник (9 480 694 байт):
   # загрузить quasar-bridge.stock.bak в /bkupgrade/data/opt/quasar-bridge/app/bin/quasar-bridge
   /etc/init.d/S96quasar-bridge start
   ```
2. Быстрое переключение только провайдера без замены бинарника: скопировать `runtime.env.gemini.bak` в `runtime.env` и выполнить `/etc/init.d/S96quasar-bridge restart`.
