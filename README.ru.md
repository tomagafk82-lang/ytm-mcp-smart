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

**YTM MCP Smart** — умный поиск и воспроизведение музыки/сказок с YouTube Music для рутованных **Яндекс Станций** (проверено на **Станции Мини 2**, `aarch64`, 238 МБ ОЗУ) **без подписки Яндекс Плюс и без внешнего домашнего сервера**.

Вместо слепого запуска первого попавшегося результата YouTube (часто — ремикс, караоке, стрим игры или другая сказка), **ytm-mcp-smart** анализирует ~25 кандидатов, исправляет опечатки распознавания речи (ASR), проверяет фактический старт звука (`status == "playing" && position_ms > 0`) и ведёт очередь воспроизведения. Дополнительное преимущество — встроенный в `quasar-bridge` быстрый Go-провайдер **GitHub Copilot OAuth** (`~1.12 с` медиана ответа, без Node.js).

---

## Главные показатели (Станция Мини 2)

| **-29.3%** на флеше | **~3×** компактнее `ytm-mcp` | **-6.7..16.5%** ОЗУ | **93.9%** реальный старт | **0** падений плеера |
| :---: | :---: | :---: | :---: | :---: |
| `12.17 МБ` вместо `17.21 МБ` *(с AirPlay PCM)* | `2.62 МБ` вместо `7.73 МБ` *(UPX 5.2.1)* | `35,072–39,168 kB` вместо `41,996 kB` `VmRSS` | `31 / 33` живых запросов (`playing` + `pos > 0`) | За 40 запросов (тест + стресс-тест) |

> **Честные ограничения:** Все замеры сняты на нашей Станции Мини 2 (`linux/arm64`). Сборка **ARMv7** компилируется в CI, но является **экспериментальной** (на реальном устройстве не проверялась). Для YouTube Music, ASR/TTS Яндекса и Copilot нужен интернет; условия и лимиты Copilot Free определяются GitHub.

---

## Примеры реальных голосовых команд

| Что вы говорите | Что происходит внутри | Результат |
| :--- | :--- | :--- |
| *«Алиса, поставь лекин парк нам»* | Copilot исправляет ASR-ошибку → `Linkin Park`; `ytm-mcp` отсеивает каверы и караоке | Играет **Linkin Park — Numb** (или уточнение при неоднозначности) |
| *«Включи царь солтан»* | Ошибка ASR `солтан` → `Сказка о царе Салтане`, `content_type=fairy_tale` | Играет **А.С. Пушкин — Сказка о царе Салтане** (`37:40`) |
| *«Поставь би два полковнику»* | Расшифровка `би два` → `Би-2 Полковнику никто не пишет` | Играет **Би-2 — Полковнику никто не пишет** |
| *«Включи сказку про белого бычка»* | Отсев коротких роликов и стримов; если трек №1 завис в `buffering`, автопереключение на №2 | Играет **Бычок-соломенничек** (`pos > 0` подтверждён) |
| *«Играет не то, включи другую»* | `exclude_current=true` заносит текущий трек в `/tmp/ytm-mcp-rejected.json` и выбирает следующий | Переключает на другую версию / трек |
| *«Поставь на паузу»* / *«Что сейчас играет»* / *«Следующий трек»* | Правило `speaker_playback` направляет локально в `ytm-mcp` (`control_playback` / `now_playing` / очередь) | Ставит на паузу, называет трек или берёт следующий из очереди |

---

## Сравнение с оригинальными компонентами

| Возможность | Оригинальный `ytm-mcp` + штатный `quasar-bridge` | **YTM MCP Smart (`v1.0.0-rc.3`)** |
| :--- | :--- | :--- |
| **Выбор трека** | Слепой запуск индекса №0 из поиска | Ранжирование ~25 кандидатов по названию, исполнителю, расстоянию Левенштейна, типу и длительности |
| **Фильтр каверов и пародий** | Отсутствует (часто включает ремиксы, караоке, стримы) | Штрафует `tribute`, `instrumental`, `karaoke`, `cover`, `slowed`, `remix`, если их не просили |
| **Сомнительный результат** | Запускает воспроизведение сразу | При `medium`/`low` `confidence` возвращает топ-5 кандидатов модели **без** запуска звука |
| **Проверка старта звука** | Считает команду успешной сразу после вызова | Ждёт `status == "playing" && position_ms > 0`; при залипании/403 пробует следующего кандидата |
| **Стабильность плеера** | Конкурентные вызовы могли вешать/перезапускать `ytm-alice` | Сериализация через мьютекс `ytmMu` + таймаут `12 с` + автоповтор (`0` падений за 40 запросов) |
| **Очередь и отклонённые треки** | Очередь из 1 трека при запуске по URL | Очередь `/tmp/ytm-mcp-queue.json` (`next`) и кэш `/tmp/ytm-mcp-rejected.json` *(сбрасываются при ребуте)* |
| **ИИ-бэкенд** | Внешний API-ключ / ChatGPT / тяжёлый Node SDK (`176 МБ`) | Встроенный Go **GitHub Copilot OAuth** (`auto:fast` `1.12–1.16 с`, `0.0%` квоты в 20× тесте) + fallback |
| **AirPlay и штатная Алиса** | Поддерживаются | **Полностью сохранены** (`station-pcm-package` встроен; таймеры и умный дом работают через Яндекс) |

---

## Поддерживаемые команды и совместимость

- **Музыка, сказки, аудиокниги (`play_music`):** `query`, `track_id`, `content_type` (`auto`, `music`, `fairy_tale`, `audiobook`), `exclude_current`, `exclude_ids`.
- **Управление воспроизведением (`control_playback`):** `pause`, `resume`, `stop`, `next`, `previous`, `like`, `dislike`, `repeat`, `repeat-off`, `shuffle-on`, `shuffle-off`, `seek` (`seconds`).
- **Статус (`now_playing`):** возвращает `id`, `title`, `artists`, `duration`, `position` и `status`.
- **Персонализируемое Утреннее шоу (`morning_briefing`, `morning_config`):** по команде *«Доброе утро»* — прогноз погоды на весь день (по явно заданному городу или координатам, без привязки к IP), параллельные RSS-ленты (`Новости`, `Наука`, `Технологии`, `Спорт` + свои RSS с проверкой SSRF), исторические события из Википедии, проверяемые факты и мудрость дня, семейный фильтр, долговременная защита от повторов (`/data/opt/ytm-morning-seen.json`) и запуск музыки через `ytm-mcp` по завершении TTS (строгая корреляция по `requestTag` на `RequestStat` `finished_reported`, мгновенная отмена по *«Стоп»*). Настройка голосом: *«Настрой утреннее шоу: город Казань, темы наука и спорт»*.
- **Совместимость:** `ytm-mcp` работает по стандартному протоколу MCP (`stdio`) и совместим **как** с нашим доработанным `quasar-bridge`, **так и** с оригинальным [`skrashevich/quasar-bridge`](https://github.com/skrashevich/quasar-bridge) (режим `YTM_ONLY=1`).

### Предварительные требования
- Рутованная Яндекс Станция с доступом по ADB или SSH.
- Установленный [`ytm-alice`](https://github.com/SPAWNRYS-ban/ytm-alice) (`v0.7.8` или [`dimakokh/ytm-alice v0.7.8-fork`](https://github.com/dimakokh/ytm-alice/releases/tag/v0.7.8-fork)) в `/data/yam/bin/ytm-alice`.
- Установленный [`quasar-bridge`](https://github.com/skrashevich/quasar-bridge) в `/bkupgrade/data/opt/quasar-bridge`.

---

## Установка, обновление и откат

### Режим 1: Полная установка (`ytm-mcp` + `quasar-bridge` с Copilot OAuth и AirPlay PCM)
```sh
curl -fsSL https://github.com/tomagafk82-lang/ytm-mcp-smart/releases/download/v1.0.0-rc.5/install.sh | sh
```
*(Скрипт сам определяет `arm64`/`armv7`, проверяет >= 12 МБ свободного места, сверяет `SHA256SUMS`, делает бэкап, проверяет `-check-config` и здоровье службы и автоматически откатывается при сбое.)*

### Режим 2: Только `ytm-mcp` (без замены `quasar-bridge`)
```sh
curl -fsSL https://github.com/tomagafk82-lang/ytm-mcp-smart/releases/download/v1.0.0-rc.5/install.sh | YTM_ONLY=1 sh
```

### Настройка Copilot OAuth (полный режим)
```sh
/bkupgrade/data/opt/quasar-bridge/app/bin/quasar-bridge -config /data/opt/quasar-bridge/config.json -copilot-auth login
```
Параметры в `/bkupgrade/data/opt/quasar-bridge/runtime.env` (`0600`):
```sh
QUASAR_MODE='hybrid'
QUASAR_LLM_API='copilot'
QUASAR_LLM_BASE_URL='https://api.individual.githubcopilot.com'
QUASAR_LLM_MODEL='gpt-4.1'
QUASAR_LLM_COPILOT_AUTH_FILE='/bkupgrade/data/opt/quasar-bridge/copilot_oauth.json'
QUASAR_FAST_TOOL_REPLY='1'
QUASAR_MCP_PERSISTENT='1'
# Рекомендуемый резервный провайдер
QUASAR_LLM_FALLBACK_URL='https://generativelanguage.googleapis.com/v1beta/openai'
QUASAR_LLM_FALLBACK_MODEL='gemini-3.5-flash-lite'
QUASAR_LLM_FALLBACK_API='chat_completions'
QUASAR_LLM_FALLBACK_API_KEY='<YOUR_FALLBACK_KEY>'
```

### Обновление и откат
- **Обновление до последнего совместимого релиза:** `update.sh` (находит последний тег через GitHub API и запускает `install.sh`).
- **Ручной откат:** `rollback.sh` (восстанавливает `.bak`-бинарники и `runtime.env.bak`, перезапускает `S96quasar-bridge`).

---

## Надёжность и производительность
- **Автозапуск после перезагрузки:** `S96quasar-bridge` поднимается автоматически; `copilot_oauth.json` и `runtime.env` хранятся в `/bkupgrade` с правами `0600` (не попадают в логи). Примечание: `/tmp/ytm-mcp-queue.json` и `/tmp/ytm-mcp-rejected.json` находятся в `tmpfs` и очищаются при перезагрузке.
- **Copilot Free и скорость:** в 20× бенчмарке прямой OAuth `auto:fast` показал медиану **`1.159 с`** (**в 2.2× быстрее** SDK с `2.567 с`) при расходе квоты `chat` `0.0%` (`199/200`). При `401`/`403`/`429`/`5xx` или потере сети срабатывает автоматический fallback.
- **Задержки на живой службе:** `p50 = 4,103 мс` (`p95 = 18,904 мс` при переборе кандидатов из-за CDN-403) по 35 запросам; `93.9%` (`31/33`) подтверждённых стартов (`playing` + `pos > 0`). Подробности в [docs/BENCHMARKS.md](docs/BENCHMARKS.md).

---

## FAQ и диагностика проблем
- **В прошивке колонки нет `curl` или `wget`.**
  Скачайте `ytm-mcp-smart-linux-arm64.tar.gz` и `SHA256SUMS` на ПК, скопируйте в `/tmp/` по ADB/SCP, проверьте `sha256sum` и распакуйте через `gzip -dc ytm-mcp-smart-linux-arm64.tar.gz | tar -xf -` (в BusyBox `tar` нет флага `-z`).
- **Ошибка `-check-config`: `hybrid mode requires LLM URL and model`.**
  Перед ручной проверкой подгрузите `runtime.env`: `set -a; . /bkupgrade/data/opt/quasar-bridge/runtime.env; set +a`. В `install.sh` это уже делается автоматически в подоболочке.
- **Трек не запустился или завис в `buffering`.**
  YouTube CDN на некоторых треках отдаёт `HTTP 403` на чанке `1048576-2097151`. `ytm-mcp` отслеживает `pos == 0` и сам переключается на следующего кандидата, либо можно сказать *«включи другую»*.
- **Где смотреть логи?**
  `tail -n 50 /bkupgrade/data/opt/quasar-bridge/service.log` (ротация при 1 МБ) и `tail -n 30 /tmp/ytm-mcp.log`.

## Благодарности и лицензии
- Проект распространяется под лицензией **Apache-2.0** ([LICENSE](LICENSE)).
- Основан на [`skrashevich/quasar-bridge`](https://github.com/skrashevich/quasar-bridge) (Apache-2.0, `NOTICE`, `THIRD_PARTY_NOTICES` сохранены) и [`SPAWNRYS-ban/ytm-alice`](https://github.com/SPAWNRYS-ban/ytm-alice) / [`dimakokh/ytm-alice`](https://github.com/dimakokh/ytm-alice).
