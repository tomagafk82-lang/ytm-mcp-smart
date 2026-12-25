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

**YTM MCP Smart** превращает рутованную **Яндекс Станцию** в быструю и умную голосовую колонку **без подписки Яндекс Плюс и без внешнего домашнего сервера** (проверено на **Станции Мини 2**, `aarch64`, 238 МБ ОЗУ).

Проект объединяет и развивает идеи [`skrashevich/quasar-bridge`](https://github.com/skrashevich/quasar-bridge) и [`SPAWNRYS-ban/ytm-alice`](https://github.com/SPAWNRYS-ban/ytm-alice): штатные быстрые команды остаются в Яндексе, управление музыкой работает напрямую без нейросети, а поиск треков/сказок, исправление ошибок распознавания речи (ASR), диалог с контекстом и персональное Утреннее шоу выполняются автономно прямо на колонке.

---

## Главные показатели (Станция Мини 2)

| **`< 0,1 с`** пауза / стоп | **`0,9–1,6 с`** ответ ИИ | **~3×** компактнее `ytm-mcp` | **`-29%`** на флеше | **`0`** падений плеера |
| :---: | :---: | :---: | :---: | :---: |
| Прямой контроллер `YTMPlayback` **без LLM** | `gpt-4.1` + постоянный MCP-пул (`0x` квоты) | `2,62 МБ` вместо `7,73 МБ` *(UPX)* | `12,17 МБ` вместо `17,21 МБ` *(с AirPlay PCM)* | Сериализация + прямой сокет `control.sock` |

> **Честные рамки:** Все замеры сняты на физической **Станции Мини 2** (`linux/arm64`, 238 МБ ОЗУ). Сборка **ARMv7** компилируется в CI, но является **экспериментальной** (на железе не проверялась). Для YouTube Music, ASR/TTS Яндекса и GitHub Copilot нужен интернет; условия и лимиты Copilot Free определяются GitHub.

---

## Как колонка работает: 3 быстрых контура

Вместо того чтобы гонять каждую фразу через облачную нейросеть, система делит запросы на три уровня — чтобы не быть медленнее штатной Алисы и не конфликтовать с ней:

```mermaid
flowchart LR
    U["Голосовая команда"] --> QB["Quasar Bridge"]
    QB -->|"Таймеры, погода, время, громкость, умный дом, AirPlay"| YA["Контур 1: Яндекс / AirPlay<br/>~0,4–0,6 с"]
    QB -->|"Пауза, стоп, дальше, что играет<br/>(только если ytm-alice активен)"| PB["Контур 2: YTMPlayback<br/>напрямую без LLM, <0,1 с"]
    QB -->|"Музыка, сказки, вопросы, диалог, Утреннее шоу"| AI["Контур 3: Copilot gpt-4.1<br/>+ постоянный ytm-mcp"]
    AI -->|"Unix-сокет control.sock"| YTM["ytm-alice"]
    PB -->|"Unix-сокет control.sock"| YTM
```

1. **Контур 1 — Штатный Яндекс и AirPlay (`~0,4–0,6 с`):** погода, время, день недели, таймеры, будильники, громкость, «найди телефон», умный дом, пробки, AirPlay. Если `ytm-alice` **не играет**, команды *«стоп»*, *«хватит»*, *«выключи»* уходят в Яндекс — звенящие таймеры и будильники останавливаются мгновенно.
2. **Контур 2 — Прямое управление плеером без нейросети (`<0,1 с`):** когда в `ytm-alice` играет или стоит на паузе музыка, встроенный `YTMPlayback` перехватывает *«пауза», «стоп», «хватит», «выключи», «продолжи», «дальше», «следующая», «предыдущая», «сначала», «что сейчас играет»* **до LLM** — с сохранением приоритета AirPlay.
3. **Контур 3 — Умный мозг (`gpt-4.1` + постоянный `ytm-mcp`):** вопросы ребёнка и взрослых с памятью диалога (`0,9–1,6 с`), умный поиск музыки/сказок с исправлением ASR, перебор альтернатив при ошибке и Утреннее шоу.

---

## Примеры реальных голосовых команд

| Что вы говорите | Что происходит под капотом | Результат |
| :--- | :--- | :--- |
| *«Алиса, включи Арию»* | Бонус `full_artist_match` сразу даёт `high`, запускает хит и сохраняет очередь Арии с привязкой `anchor_id` | Сразу играет **Ария — Осколок Льда** (не переспрашивает «какую песню?») |
| *«Алиса, следующая»* | `YTMPlayback` без LLM берёт следующий трек из привязанной очереди исполнителя | Включает **Ария — Потерянный Рай** (а не случайное радио) |
| *«Включи соад»* / *«System of a Down»* | `gpt-4.1` расшифровывает `SOAD`, 4-буквенный стемминг не путает с `Soap`, `full_artist_match` побеждает однословный трек `System` | Играет **System Of A Down — Chop Suey!** → *«Следующая»* → **Aerials** |
| *«Включи Буланова ясный мой свет»* | Строгий regex `yandex_smart_home` отличает песню от команды включения света в комнате | Играет **Татьяна Буланова — Ясный мой свет** (не требует «Плюс») |
| *«Включи арию Кощея из сказки Сектора Газа»* | Штраф `missing_N` отсеивает чужую «Арию царевны»; срабатывает fallback-поиск во вкладке «Видео» (`видео ...`) | Находит оригинальный трек 1994 года *(при поддержке `видео ` в `ytm-alice`)* |
| *«Включи зима холода одинокие дома»* | Бонус `title_in_query` находит точное многословное название внутри пропетой строчки | Сразу играет **Андрей Губин — Зима-холода** |
| *«Включи царь солтан»* | Исправление ASR `солтан` → `Сказка о царе Салтане`, `content_type=fairy_tale` | Играет **А.С. Пушкин — Сказка о царе Салтане** (`37:40`) |
| *«Играет не то, включи другую»* | `exclude_current` (плюс автоисключение уже играющего трека при повторе запроса) заносит ID в `/tmp/ytm-mcp-rejected.json` | Переключает на другую версию, не зацикливаясь на одном треке |
| *«Пауза»* / *«Что сейчас играет»* / *«Стоп»* | При активном `ytm-alice` → прямой `YTMPlayback` без LLM (`<0,1 с`); в простое → Яндекс (таймер/будильник) | Мгновенная реакция без задержки облачной нейросети |
| *«Доброе утро»* | Параллельно: погода по координатам, RSS-новости, история Википедии, факт, мудрость → музыка после окончания TTS | Персональное утреннее шоу с автостартом музыки по `requestTag` |

---

## Сравнение с оригинальными репозиториями

| Возможность | [`skrashevich/quasar-bridge`](https://github.com/skrashevich/quasar-bridge) *(v0.8.2)* | [`SPAWNRYS-ban/ytm-alice`](https://github.com/SPAWNRYS-ban/ytm-alice) *(v0.7.8)* | **YTM MCP Smart (`v1.0.0-rc.6`)** |
| :--- | :--- | :--- | :--- |
| **Роль в системе** | Прокси Алисы + LLM + Home Assistant + AirPlay | Плеер YouTube Music (голос, веб-панель, CLI) | **Умная связка `ytm-mcp` + доработанный `quasar-bridge`** |
| **Выбор трека из поиска** | Нет встроенного YTM-поиска | Берёт 1-й результат поиска; без исправления ASR | Ранжирование ~25 кандидатов (Левенштейн, артист, строки песен, штраф за пропущенные слова и каверы/караоке, `confidence`-гейтинг) |
| **Поиск редких альбомов / сказок** | — | Только вкладка «Песни» | Автоматический fallback на вкладку «Видео» (`видео <запрос>`) и автоисключение повторяющегося ошибочного трека |
| **Проверка старта звука** | — | Запуск в фоне | `ytm-mcp` общается напрямую по Unix-сокету `control.sock` (`80 мс` опрос), ждёт реальный `playing` и сам пробует следующего кандидата при ошибке/403 |
| **Очередь по исполнителю** | Только для HTTP-плейлистов | Переключается на радио YouTube | Привязанная очередь (`anchor_id`) по запрошенному исполнителю/поиску + фоновый `prewarm_track`, затем радио |
| **Управление плеером (`пауза/стоп/дальше`)** | `PlaybackController` только для встроенного HTTP-плеера | Перехват через `voiceLoop` (может конфликтовать с `quasar-bridge`) | **`YTMPlayback` в `Engine.Playback` без LLM (`<0,1 с`)** с приоритетом AirPlay и пропуском в Яндекс в простое (таймеры не ломаются) |
| **ИИ-провайдер и скорость MCP** | OpenAI / ChatGPT OAuth; MCP-процесс запускается на каждый запрос | Без нейросети | Встроенный Go **GitHub Copilot OAuth** (`gpt-4.1`, `0x` квоты, без Node.js) + **постоянный MCP-пул** (`-500..800 мс`) + fallback |
| **Защита от ложных срабатываний и галлюцинаций** | Базовая | — | Отмена по `SpotterValidation`, запрет фразы *«Включаю...»* без `status=playing`, очистка markdown из TTS |
| **Утреннее шоу и погода** | Погода через Яндекс | — | `morning_briefing` / `morning_config` (погода по координатам, RSS, Википедия, семейный режим, синхронизация TTS по `requestTag`) + `get_weather` |
| **Ротация логов на флеше** | Только при перезапуске *(фикс в PR #137)* | — | Встроен `logguard` (ротация `service.log` на 1 МБ через `copytruncate`) |

---

## Что входит в релиз и как устроено с `ytm-alice`

В релизный архив **YTM MCP Smart** входят два бинарника + скрипты установки:
1. **`ytm-mcp`** — умный MCP-сервер (поиск, ранжирование, очередь, проверка старта, Утреннее шоу, погода). Полностью совместим по стандартному MCP `stdio` как с нашим, так и с **оригинальным** `skrashevich/quasar-bridge` (`YTM_ONLY=1`).
2. **`quasar-bridge`** — форк `v0.8.2` с сохранённым AirPlay PCM (`station-pcm-package`), встроенным GitHub Copilot OAuth, `YTMPlayback` без LLM, постоянным MCP-пулом, `SpotterValidation`, TTS-корреляцией и `logguard`.

> **Важно про `ytm-alice`:** бинарник `ytm-alice` **не входит** в архив `ytm-mcp-smart` и ставится отдельно из [`SPAWNRYS-ban/ytm-alice`](https://github.com/SPAWNRYS-ban/ytm-alice) (`v0.7.8`). `ytm-mcp` работает со стоковым `ytm-alice v0.7.8` напрямую через `/tmp/ytm-alice-run/control.sock` (с авто-fallback на CLI `--json`). Расширенные функции (`видео <запрос>` и `prewarm_track`) активируются автоматически, если поддерживаются вашим `ytm-alice`, и безопасно игнорируются на стоковой версии.
>
> **Замечание по совместимости:** в апстримном коммите PR #41 (`SPAWNRYS-ban/ytm-alice@6ac9a42`) есть регрессия в `voiceLoop` (`if !ok` безусловно отправляет `cancelDialog` даже при `youtube_only: false`), из-за которой колонка обрывает ответы Алисы. Если вы собираете `ytm-alice` из `main` после PR #41 — уберите этот блок `cancelDialog` внутри `if !ok` (или используйте стабильный релиз `v0.7.8`).

---

## Поддерживаемые инструменты MCP

- **`play_music`:** `query`, `track_id`, `content_type` (`auto`, `music`, `fairy_tale`, `audiobook`), `exclude_current`, `exclude_ids`.
- **`control_playback`:** `pause`, `resume`, `stop`, `next`, `previous`, `like`, `dislike`, `repeat`, `repeat-off`, `shuffle-on`, `shuffle-off`, `seek` (`seconds`).
- **`now_playing`:** текущий `id`, `title`, `artists`, `duration`, `position`, `status`.
- **`morning_briefing` / `morning_config`:** персонализируемое Утреннее шоу с настройкой голосом (*«Настрой утреннее шоу: город Казань, темы наука и спорт»*), явными координатами (`/data/opt/ytm-morning-config.json`), проверкой SSRF для RSS и памятью показанного контента (`/data/opt/ytm-morning-seen.json`).
- **`get_weather`:** текущая погода и прогноз на день по сохранённым координатам или названному городу.

---

## Установка, настройка и откат

### Предварительные требования
- Рутованная Яндекс Станция с доступом по ADB или SSH.
- Установленный [`ytm-alice`](https://github.com/SPAWNRYS-ban/ytm-alice) (`v0.7.8`) в `/data/yam/bin/ytm-alice`.
- Установленный [`quasar-bridge`](https://github.com/skrashevich/quasar-bridge) в `/bkupgrade/data/opt/quasar-bridge`.

### Режим 1: Полная установка (`ytm-mcp` + `quasar-bridge` с Copilot OAuth, `YTMPlayback` и AirPlay PCM)
```sh
curl -fsSL https://github.com/tomagafk82-lang/ytm-mcp-smart/releases/download/v1.0.0-rc.6/install.sh | sh
```
*(Автоопределение `arm64`/`armv7`, проверка >= 12 МБ свободного места, сверка `SHA256SUMS`, бэкап, `-check-config`, проверка здоровья и автоматический откат при сбое.)*

### Режим 2: Только `ytm-mcp` (оставить ваш текущий `quasar-bridge`)
```sh
curl -fsSL https://github.com/tomagafk82-lang/ytm-mcp-smart/releases/download/v1.0.0-rc.6/install.sh | YTM_ONLY=1 sh
```

### Авторизация Copilot OAuth и `runtime.env` (полный режим)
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
# Рекомендуемый резервный провайдер (при 401/403/429/5xx)
QUASAR_LLM_FALLBACK_URL='https://generativelanguage.googleapis.com/v1beta/openai'
QUASAR_LLM_FALLBACK_MODEL='gemini-3.5-flash-lite'
QUASAR_LLM_FALLBACK_API='chat_completions'
QUASAR_LLM_FALLBACK_API_KEY='<YOUR_FALLBACK_KEY>'
```

### Рекомендуемые правила маршрутизации (`config.json`)
Чтобы песни со словами *«свет», «шторм», «лампа»* не уходили в умный дом, а *«стоп/хватит»* в простое глушили таймеры Яндекса:
- `idle_stop_yandex` → `yandex` (ловит *стоп/пауза/хватит/выключи/тихо*, **когда `ytm-alice` не играет**; при активной музыке их заранее перехватывает `YTMPlayback`).
- `yandex_smart_home` → строгий regex `^(?:алиса )?(?:включи|выключи|открой|закрой|погаси|зажги) (?:весь |всю |все )?(?:свет|лампу|люстру|розетку|телевизор|кондиционер|увлажнитель|пылесос|чайник|шторы)(?: (?:в|на|во) .*)?$` → `yandex`.
- `music_playback_llm` → `llm` (до `yandex_utilities`).
- `yandex_utilities` → `yandex` (погода, время, день недели, громкость, выключи звук, пробки, курс валют, таймеры, найди телефон).

### Обновление и откат
- **Обновление:** `update.sh` (находит последний тег через GitHub API и запускает `install.sh`).
- **Откат:** `rollback.sh` (восстанавливает `.bak`-бинарники и `runtime.env.bak`, перезапускает `S96quasar-bridge`).

---

## Производительность, надёжность и FAQ

Подробные таблицы замеров, сравнение `Copilot OAuth` vs `SDK`, этапы оптимизации и замеры памяти — в [docs/BENCHMARKS.md](docs/BENCHMARKS.md).

- **Нет `curl`/`wget` на колонке:** скачайте `ytm-mcp-smart-linux-arm64.tar.gz` и `SHA256SUMS` на ПК, залейте в `/tmp/` по ADB/SCP, проверьте `sha256sum` и распакуйте `gzip -dc ytm-mcp-smart-linux-arm64.tar.gz | tar -xf -` (BusyBox `tar` не поддерживает `-z`).
- **Ошибка `-check-config`: `hybrid mode requires LLM URL and model`:** перед ручной проверкой подгрузите `set -a; . /bkupgrade/data/opt/quasar-bridge/runtime.env; set +a` (`install.sh` делает это сам).
- **Где смотреть логи:** `tail -n 50 /bkupgrade/data/opt/quasar-bridge/service.log` (авторотация `logguard` при 1 МБ) и `tail -n 30 /tmp/ytm-mcp.log` (ротация при 256 КБ).
- **После перезагрузки:** `S96quasar-bridge` стартует автоматически; `copilot_oauth.json`, `runtime.env` и настройки/история Утреннего шоу хранятся на флеше (`/bkupgrade` / `/data/opt`). Очередь `/tmp/ytm-mcp-queue.json` и кэш `/tmp/ytm-mcp-rejected.json` лежат в `tmpfs` и очищаются при перезагрузке.

## Благодарности и лицензии
- Лицензия проекта — **Apache-2.0** ([LICENSE](LICENSE)).
- Основан на [`skrashevich/quasar-bridge`](https://github.com/skrashevich/quasar-bridge) (Apache-2.0; `NOTICE` и `THIRD_PARTY_NOTICES` сохранены) и работает в связке с [`SPAWNRYS-ban/ytm-alice`](https://github.com/SPAWNRYS-ban/ytm-alice) / [`dimakokh/ytm-alice`](https://github.com/dimakokh/ytm-alice).
