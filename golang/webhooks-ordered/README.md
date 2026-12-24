# Вебхуки мечты

Шлюз принимает подписанные вебхуки платёжного провайдера, сразу отпускает отправителя, а затем обрабатывает события пулом воркеров: без дублей, по порядку и строго по одному на заказ. Нужен только Postgres.

Почему сделано именно так: [DECISIONS.md](DECISIONS.md).

```
POST /v1/payments/webhooks
  подпись → INSERT … ON CONFLICT DO NOTHING → 200
                      │
               webhook_events  ← чистка по таймеру
                      │
  воркер: блокировка заказа → самое раннее событие → изменение заказа → done
                      │
                   orders  → GET /v1/orders/{order_id}
```

## Запуск

Нужны Go (версия указана в `apps/gateway/go.mod`) и Docker.

```bash
cp env.example env.local
make bootstrap
make run_infra          # Postgres на порту 5433, занимает терминал
make migrate_gateway
make run_gateway        # http://localhost:2024, занимает терминал
make run_sender
```

`run_sender` создаёт 50 заказов, шлёт их события вперемешку, с дублями и параллельно, а потом сверяет каждый заказ с ожидаемым.

## Что будет без критической секции

Остановите шлюз и запустите его с выключенной блокировкой:

```bash
make run_gateway_unsafe
make run_sender
```

Отправитель сообщит о неверных заказах: параллельные оплаты затирают друг друга, `paid_cents` меньше оплаченного.

## Тесты

```bash
make test
```

Работают с настоящим Postgres из docker-compose, в отдельной базе `webhooks_test`: её таблицы очищаются перед каждым тестом.

## Где что лежит

| Что | Где |
| --- | --- |
| Подпись | `internal/service/signature` |
| Приём | `internal/controller/v1/webhooks`, `internal/service/webhook` |
| Пул воркеров, критическая секция, повторы | `internal/service/processor` |
| Все запросы к таблице событий | `internal/repository/webhook_event` |
| Правила заказа | `internal/domain/order.go` |
| Чистка | `internal/service/cleaner` |
| Настройки | `internal/domain/config.go`, `env.example` |

Метрики: `/metrics`, счётчики `webhooks_received_total` и `webhooks_processed_total`.
