# Сервис сокращения ссылок

Учебный HTTP-сервис на Go. Он создаёт короткие URL, перенаправляет по ним и показывает пользователю его собственные ссылки. Требуется Go 1.22 или новее. Используется стандартная библиотека.

## Запуск и проверка

Из корня проекта, где находится `go.mod`, запустите сервер.

```text
go run ./cmd/shortener
```

Сервис слушает на `http://localhost:8080`. Для проверки запустите тесты из той же папки в отдельном терминале.

```text
go test ./...
```

## API

| Метод и путь | Поведение |
|---|---|
| `POST /api/shorten` | Принимает JSON с полем `url` и возвращает `200 OK` с полем `result`. При некорректном JSON или URL возвращает `400 Bad Request`. |
| `GET /{id}` | Возвращает `307 Temporary Redirect` с исходным URL в заголовке `Location`. Неизвестный идентификатор даёт `404 Not Found`. |
| `GET /api/user/urls` | Возвращает массив с полями `short_url` и `original_url` только для текущего пользователя. Пустой список даёт `204 No Content`, а некорректный формат cookie даёт `401 Unauthorized`. |

Cookie `user_id` содержит идентификатор и HMAC-SHA256 в формате `userID:signature`. При сокращении ссылки отсутствующая или невалидная cookie заменяется новой. На маршруте списка отсутствующая cookie или неверная подпись дают новую cookie и `204`. Пустая cookie, значение без идентификатора или нарушение формата `userID:signature` дают `401`.

Ссылки хранятся в памяти. Ключ подписи создаётся при запуске. После перезапуска ссылки удаляются, а ранее выданные cookie заменяются при следующем запросе.

## Пример для PowerShell

Создайте короткую ссылку и сохраните cookie в сеансе PowerShell.

```powershell
$body = '{"url":"https://go.dev/doc/"}'
$shortened = Invoke-RestMethod -Method Post http://localhost:8080/api/shorten -ContentType 'application/json' -Body $body -SessionVariable shortenerSession
$shortened.result
```

Проверьте редирект. В заголовках ответа должны быть статус `307` и `Location: https://go.dev/doc/`.

```powershell
curl.exe -i $shortened.result
```

Получите список ссылок с той же cookie. В нём должна быть созданная пара `short_url` и `original_url`.

```powershell
Invoke-RestMethod http://localhost:8080/api/user/urls -WebSession $shortenerSession
```

Проверьте ответы `404` для неизвестной ссылки, `204` для запроса без cookie и `401` для пустой cookie.

```powershell
curl.exe -i http://localhost:8080/unknown
curl.exe -i http://localhost:8080/api/user/urls
curl.exe -i --cookie 'user_id=' http://localhost:8080/api/user/urls
```
