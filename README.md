# Сервис сокращения URL

HTTP-сервис, который сокращает ссылки, перенаправляет по ним и показывает
пользователю список его ссылок. Пользователь определяется по подписанной cookie.

Данные хранятся в памяти процесса и пропадают после перезапуска. Внешних
зависимостей нет, только стандартная библиотека.

## Запуск

Нужен Go 1.22 или новее. Команды выполняются из корня репозитория.

```bash
go run ./cmd/shortener
```

Сервис запустится на `http://localhost:8080`. Адрес задан константами в
`cmd/shortener/main.go`.

## Тесты

```bash
go test ./...
```

## API

| Запрос | Что делает | Ответы |
|---|---|---|
| `POST /api/shorten` | создаёт короткую ссылку | `201`; `400` — некорректный JSON или URL |
| `GET /{id}` | перенаправляет на оригинальный URL | `307`; `404` — ссылка не найдена |
| `GET /api/user/urls` | возвращает ссылки текущего пользователя | `200`; `204` — ссылок нет; `401` — в cookie нет ID пользователя |

Принимаются только абсолютные адреса `http://` и `https://`. Каждый запрос на
сокращение создаёт новую короткую ссылку, даже если такой URL уже сокращали.

### Примеры запросов

Создать короткую ссылку и сохранить cookie в файл:

```bash
curl -i -c cookies.txt -X POST http://localhost:8080/api/shorten \
  -H "Content-Type: application/json" \
  -d '{"url": "https://example.com/some/long/path"}'
```

```json
{"result":"http://localhost:8080/Ab3dE_9x"}
```

Перейти по короткой ссылке (подставьте свой идентификатор):

```bash
curl -i http://localhost:8080/Ab3dE_9x
```

Получить список своих ссылок:

```bash
curl -i -b cookies.txt http://localhost:8080/api/user/urls
```

```json
[{"short_url":"http://localhost:8080/Ab3dE_9x","original_url":"https://example.com/some/long/path"}]
```

То же в PowerShell:

```powershell
Invoke-RestMethod -Method Post -Uri http://localhost:8080/api/shorten `
  -ContentType "application/json" `
  -Body '{"url": "https://example.com/some/long/path"}' -SessionVariable session
Invoke-RestMethod -Uri http://localhost:8080/api/user/urls -WebSession $session
```

## Cookie

Cookie `user_id` имеет вид `userID:signature`, где `signature` — HMAC-SHA256 от
`userID` в шестнадцатеричном виде.

| Состояние cookie | `POST /api/shorten` | `GET /api/user/urls` |
|---|---|---|
| верная | ссылка привязывается к пользователю | `200` или `204` |
| отсутствует | новая cookie | новая cookie, `204` |
| подпись неверна | новая cookie | новая cookie, `204` |
| пустая, без разделителя `:` или без ID | новая cookie | `401` |

Ключ подписи хранится в константе только потому, что проект учебный.

## Структура

```
cmd/shortener/     точка входа
internal/app/      HTTP-хендлеры и логика сокращения
internal/auth/     выдача и проверка подписанной cookie
internal/storage/  хранилище в памяти
```
