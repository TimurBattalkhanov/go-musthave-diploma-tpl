# Гофермарт — накопительная система лояльности

Пользователь регистрируется, загружает номера заказов, получает за них баллы и списывает баллы в счёт
новых заказов. Сколько баллов положено за заказ, решает внешняя система расчёта начислений (accrual):
сервис опрашивает её в фоне и зачисляет баллы на счёт.

Техническое задание — в [SPECIFICATION.md](SPECIFICATION.md).

## Конфигурация

| Флаг | Переменная окружения     | По умолчанию     | Назначение                                                |
|------|--------------------------|------------------|-----------------------------------------------------------|
| `-a` | `RUN_ADDRESS`            | `localhost:8080` | адрес и порт сервиса                                      |
| `-d` | `DATABASE_URI`           | —                | строка подключения к PostgreSQL, обязательна              |
| `-r` | `ACCRUAL_SYSTEM_ADDRESS` | —                | адрес accrual со схемой, например `http://localhost:8081` |
| `-s` | `SECRET`                 | случайный        | секрет для подписи токенов                                |
| `-c` | `ACCRUAL_CONCURRENCY`    | 10               | значение параллелизма для запросов Accrual                |

Переменная окружения приоритетнее флага. Если секрет не задан, он генерируется при каждом запуске, и
выданные ранее токены перестают действовать.

## Запуск

Нужны Go 1.26+, Docker и три компонента: PostgreSQL, accrual и сам сервис. Команды выполняются из корня
репозитория.

**1. PostgreSQL** — один контейнер, отдельные базы для сервиса и accrual:

```bash
docker run -d --name gophermart-pg -p 127.0.0.1:5432:5432 -e POSTGRES_HOST_AUTH_METHOD=trust postgres
docker exec gophermart-pg psql -U postgres -c "CREATE DATABASE gophermart"
docker exec gophermart-pg psql -U postgres -c "CREATE DATABASE accrual"
```

База запущена без пароля и доступна только с этой машины — это вариант для локальной проверки.

**2. Accrual** — готовый бинарник из `cmd/accrual` под вашу платформу (`linux_amd64`, `darwin_arm64`,
`darwin_amd64`, `windows_amd64`). По умолчанию он занимает порт 8080, поэтому порт задаётся явно:

```bash
chmod +x cmd/accrual/accrual_darwin_arm64
./cmd/accrual/accrual_darwin_arm64 -a localhost:8081 \
  -d "host=localhost port=5432 user=postgres dbname=accrual sslmode=disable"
```

**3. Сервис** — в отдельном терминале; таблицы создаются при старте:

```bash
go build -o gophermart ./cmd/gophermart
./gophermart -a localhost:8080 -r http://localhost:8081 \
  -d "host=localhost port=5432 user=postgres dbname=gophermart sslmode=disable"
```

## Эндпоинты сервиса

Все ручки, кроме регистрации и входа, требуют токен: заголовок `Authorization: Bearer <token>` или
cookie `token`. Токен выдаётся при регистрации и входе и действует один час.

| Метод и путь | Назначение | Пример запроса                                   | Пример ответа |
|---|---|--------------------------------------------------|---|
| `POST /api/user/register` | регистрация | `{"login": "test-user", "password": "<пароль>"}` | токен в заголовке `Authorization` и cookie `token` |
| `POST /api/user/login` | вход | `{"login": "test-user", "password": "<пароль>"}` | токен в заголовке `Authorization` и cookie `token` |
| `POST /api/user/orders` | загрузка номера заказа | `79927398713` (текст, не JSON)                   | — |
| `GET /api/user/orders` | список заказов | —                                                | `[{"number": "79927398713", "status": "PROCESSED", "accrual": 500, "uploaded_at": "2026-11-29T11:39:38+05:00"}]` |
| `GET /api/user/balance` | баланс | —                                                | `{"current": 500.5, "withdrawn": 42}` |
| `POST /api/user/balance/withdraw` | списание баллов | `{"order": "2377225624", "sum": 42}`             | — |
| `GET /api/user/withdrawals` | история списаний | —                                                | `[{"order": "2377225624", "sum": 42, "processed_at": "2026-11-29T11:39:42+05:00"}]` |

Номера заказов проверяются алгоритмом Луна. Поле `accrual` есть только у заказов с начислением. Коды
ответов — в [SPECIFICATION.md](SPECIFICATION.md).

## Эндпоинты accrual

Сервису доступна одна ручка accrual, он вызывает её сам, в фоне:

| Метод и путь | Назначение | Пример ответа |
|---|---|---|
| `GET /api/orders/{number}` | статус расчёта и сумма начисления | `{"order": "79927398713", "status": "PROCESSED", "accrual": 500}` |

Статусы: `REGISTERED` — заказ зарегистрирован, начисление не рассчитано; `PROCESSING` — расчёт идёт;
`INVALID` — в начислении отказано; `PROCESSED` — расчёт окончен. Поле `accrual` отсутствует, если
начисления нет. Ответ `204` означает, что заказ в accrual не зарегистрирован, `429` — что превышено число
запросов; пауза до повтора приходит в заголовке `Retry-After`.

Чтобы accrual начислил баллы, заказ нужно сначала завести в нём самом. Эти два запроса не описаны
в спецификации; они проверены на бинарнике из `cmd/accrual`. Первый задаёт правило (10 % от цены товаров
со словом «Bork»), второй регистрирует заказ с чеком — за него будет начислено 700 баллов:

```bash
curl -X POST http://localhost:8081/api/goods -H "Content-Type: application/json" \
  -d '{"match": "Bork", "reward": 10, "reward_type": "%"}'

curl -X POST http://localhost:8081/api/orders -H "Content-Type: application/json" \
  -d '{"order": "79927398713", "goods": [{"description": "Чайник Bork", "price": 7000}]}'
```

## Сценарии

**Регистрация.** Cookie с токеном сохраняется в `cookies.txt` и подставляется в следующие запросы.
Для входа тот же запрос отправляется на `/api/user/login`.

```bash
curl -c cookies.txt -X POST http://localhost:8080/api/user/register \
  -H "Content-Type: application/json" -d '{"login": "test-user", "password": "<пароль>"}'
```

**Загрузка заказа.** Новый номер — `202`, повторная загрузка — `200`.

```bash
curl -b cookies.txt -X POST http://localhost:8080/api/user/orders \
  -H "Content-Type: text/plain" -d '79927398713'
```

**Заказы и баланс.** Загруженный заказ получает статус `NEW`. Сервис раз в 5 секунд опрашивает accrual:
когда тот рассчитает начисление, заказ станет `PROCESSED`, а баллы появятся на балансе. Заказ, которого
accrual не знает, остаётся в статусе `NEW` — поэтому перед загрузкой его нужно завести в accrual, как
показано выше.

```bash
curl -b cookies.txt http://localhost:8080/api/user/orders
curl -b cookies.txt http://localhost:8080/api/user/balance
```

**Списание и история.** Списать можно не больше, чем есть на балансе; иначе сервис ответит `402`.

```bash
curl -b cookies.txt -X POST http://localhost:8080/api/user/balance/withdraw \
  -H "Content-Type: application/json" -d '{"order": "2377225624", "sum": 42}'

curl -b cookies.txt http://localhost:8080/api/user/withdrawals
```

**Остановка.** Сервис и accrual останавливаются по `Ctrl+C`, база — командой `docker rm -f gophermart-pg`.
