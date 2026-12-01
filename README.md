# GopherTyper

Windows desktop dictation application written in Go. `make build` includes
microphone capture, Vosk, Whisper, Windows text injection, and the global
hotkey by default. Native builds require CGO, the respective C libraries, and
model files. Positive build tags select which optional components to compile.

## Русский

### Архитектура

```text
Микрофон -> AudioSource -> Processor[] -> PCM signed 16-bit, mono, 16 kHz
                                      -> SpeechProviderManager
                                      -> PartialResult / FinalResult
                                      -> callbacks / Windows SendInput
```

- `internal/audio`: `AudioSource`, обработчики, downmix/resampling/PCM16 и
  адаптер malgo. Добавление нового источника не меняет распознаватель.
- `internal/recognizer`: общий контракт и менеджер, который безопасно отменяет
  прежний recognizer при переключении. Vosk использует API
  `AcceptWaveform`/`PartialResult`/`Result`; Whisper один раз загружает модель
  через API whisper.cpp и передаёт ей PCM-фрагменты напрямую в памяти.
  Распознавание выполняется окнами, а не токеновым streaming.
- `internal/recognizer/cloud`: типы настроек для Google, AWS и Oracle. SDK
  адаптеры пока не реализованы; их конструкторы возвращают понятную ошибку.
- `internal/input`: доставка финального текста через Windows `SendInputTyper` и
  глобальная горячая клавиша на отдельном Win32 message thread.
- `internal/tray`: системный трей, переключение распознавания/провайдера,
  настройки и выход.
- `internal/config`: JSONC-конфигурация, переменные `GOPHERTYPER_*` и флаги командной строки.

Приоритет конфигурации: значения по умолчанию -> `settings.conf` -> окружение -> CLI.
Формат `settings.conf` — JSON с комментариями `//` и `/* ... */`; пример находится
в [settings.example.conf](settings.example.conf). Файл по умолчанию ищется в текущем
рабочем каталоге. Используйте `--config PATH`, чтобы выбрать другой файл,
`--create-default-config` — чтобы создать шаблон, `--help` — чтобы показать
параметры, а `--nodaemon` — чтобы сразу запустить диктовку в foreground-режиме без трея.
Переменные окружения имеют префикс `GOPHERTYPER_`, например `GOPHERTYPER_PROVIDER`.
Обычная команда
`make build` передаёт все native-теги по умолчанию. Список `BUILD_TAGS` можно
переопределить, чтобы выбрать только нужные части:

| Тег | Включаемый компонент |
| --- | --- |
| `malgo` | Захват аудио через malgo |
| `vosk` | Нативный распознаватель Vosk |
| `whisper` | Нативный распознаватель whisper.cpp |
| `hotkey` | Глобальная горячая клавиша Windows |
| `typer` | Ввод текста в активное Windows-окно |

Например, `make build BUILD_TAGS=malgo,vosk` собирает захват аудио и Vosk,
без Whisper, горячей клавиши и ввода текста. Чтобы собрать все компоненты,
кроме Whisper, передайте `BUILD_TAGS=malgo,vosk,hotkey,typer`. Теги выбирают
код компонентов, а не только переключают их в конфигурации. Полная сборка
требует CGO, C/C++ toolchain, Vosk SDK и whisper.cpp; `make build`
автоматически готовит Windows-зависимости. Без CGO нативные аудиомодули и
распознаватели используют заглушки.

### Сборка Windows

Требуется Go 1.22+.

```powershell
make test
make build
```

`make build` собирает полное Windows-приложение. Для portable-сборки без
микрофона, Vosk, Whisper, hotkey и ввода текста используйте `make build-windows`;
host-версию без этих компонентов можно собрать через `make build-portable`.
Для выборочного состава компонентов задайте, например,
`make build BUILD_TAGS=malgo,vosk` или
`make build BUILD_TAGS=malgo,vosk,hotkey,typer`.
Перед сборкой из Bash запустите `make SHELL=bash verify-tools`: цель проверит
наличие CLI-утилит для Go, нативной Windows-сборки и упаковки. Если чего-то не
хватает, она перечислит отсутствующие команды; источники установки указаны в
комментариях к `verify-tools` в `Makefile`.

Для CI/CD и отдельного скачивания речевых моделей используйте
`make SHELL=bash download-models`. По умолчанию цель загружает Vosk-модели
English (US), Russian, Ukrainian и Spanish, а также общую мультиязычную модель
Whisper `ggml-base.bin`. Например, чтобы скачать только Russian и Ukrainian,
задайте `MODEL_LANGUAGES="ru-RU uk-UA"`. Vosk-архивы и распакованные модели
сохраняются в `third_party/models/vosk`, Whisper-модель — в
`third_party/models/whisper`. Дополнительные языки оставлены закомментированными
в `download-models` в `Makefile`; цель не меняет настройки приложения автоматически.

Чтобы удалить результаты сборок и загрузок, локальные кеши и общий Go
build/test-кеш, выполните `make SHELL=bash clear`. Цель удаляет `bin`, `dist`,
модели и скачанные/собранные файлы в `third_party`, а также неотслеживаемые
зависимости `vendor`. Кеш Go-модулей и локальные настройки (`.env`, `go.work`,
`.vscode`) сохраняются.

Полная нативная сборка приложения выполняется из корня проекта:

```powershell
make SHELL=bash build
```

Команды сборки выполняют Bash-рецепты из `Makefile`. В Windows запускайте их из Bash
(например, Git Bash) и указывайте `SHELL=bash`, например
`make SHELL=bash build`. Нужны GNU Make, Go 1.22+, Git, CMake,
MinGW-w64 x86_64 и утилиты MSYS2, перечисленные целью `verify-tools`.
Vosk-сборка скачивает официальный
SDK и компактную английскую модель, собирает EXE и размещает рядом с ним DLL,
`settings.conf` и модели в `dist/`. `BUILD_TAGS` задаёт единственный список
включённых компонентов. Для запуска откройте
PowerShell в `dist/` и
выполните `./gophertyper.exe`. `make SHELL=bash build-windows` собирает переносимый
Windows EXE без микрофона, Vosk, Whisper, hotkey и ввода текста.
`make SHELL=bash setup-windows` только
устанавливает зависимости. Модели можно пропустить командой
`make SHELL=bash setup-windows SKIP_MODEL=1`.

Скрипт скачивает [Vosk Windows SDK 0.3.45](https://github.com/alphacep/vosk-api/releases/tag/v0.3.45)
и [компактную модель из официального каталога Vosk](https://alphacephei.com/vosk/models).
GCC поставляется отдельно от проекта; нужен полный MinGW-w64 x86_64 с заголовком
`windows.h`. Сборка проверяет наличие заголовка до запуска CGO-компиляции.

Цель `setup-windows` скачивает и распаковывает C SDK Vosk и исходники whisper.cpp,
которые используются при сборке с CGO. Whisper-модель должна быть в формате ggml;
облачные провайдеры в проекте пока остаются SDK заглушками.

Примеры команд: `make test`, `make build`, `make SHELL=bash build-windows` и
`make SHELL=bash build-portable`. Dockerfile запускает тесты и собирает переносимую
версию; контейнер не может предоставить Win32 трей, микрофон хоста или ввод в
активное окно.

## English

GopherTyper is a Windows desktop dictation application. `make build` includes
native audio capture, Vosk, Whisper, Windows text injection, and the global
hotkey by default. `BUILD_TAGS=malgo,vosk` selects only audio capture and Vosk;
to build everything except Whisper, select
`BUILD_TAGS=malgo,vosk,hotkey,typer`. Tags are affirmative-only: a component
is compiled only when its tag is listed.
Whisper links the native whisper.cpp library and loads its model once into
memory. Google Speech-to-Text, AWS Transcribe, and Oracle configuration types
are present, but their SDK adapters are not implemented.

The audio pipeline converts interleaved float samples to signed 16-bit
little-endian mono PCM at 16 kHz. Recognizers consume PCM chunks and emit
partial/final events asynchronously. Vosk provides streaming partial results.
Whisper converts incoming PCM16 windows to float samples in memory, passes them
to the loaded model, and emits each recognized segment as both a provisional
and a final event; it is not token-level streaming. Final
events are delivered through Windows `SendInputTyper` to the foreground
application. A Windows global hotkey can toggle dictation from any application.

Configuration precedence is defaults, `settings.conf`, environment variables,
then command-line flags. The file uses JSON with `//` and `/* ... */` comments;
see [settings.example.conf](settings.example.conf). The default file is read from
the current working directory. Use `--config PATH` to select another file,
`--create-default-config` to write a documented template, `--help` to list options,
and `--nodaemon` to start dictation immediately in foreground mode without the tray.
Environment variables use the `GOPHERTYPER_` prefix, for example `GOPHERTYPER_PROVIDER`.
Run
`make test` for portable tests. Docker builds and tests core code only; it
cannot host the interactive tray, access the host microphone, or inject text
into a Windows foreground window.
Before building from Bash, run `make SHELL=bash verify-tools` to check the
required Go, MinGW-w64, CMake, download, and packaging utilities. The Makefile
comments explain each command's role and where to install it.
Build the native Windows distribution, including Whisper, with
`make SHELL=bash build`.
For CI/CD model downloads, run `make SHELL=bash download-models`; select
languages with `MODEL_LANGUAGES="ru-RU uk-UA"`. The target fetches per-language
Vosk models under `third_party/models/vosk` and one shared multilingual Whisper
model under `third_party/models/whisper`.
Run `make SHELL=bash clear` to remove build/download artifacts, local caches,
untracked vendored dependencies, and the shared Go build/test caches. The Go
module cache and local settings are preserved.
