# SSO + SCIM на Better Auth

Учебный стенд: как корпоративный клиент подключает к приложению свой IdP. Потоки (OIDC, SAML, SCIM и другие) добавляются по одному. Сейчас есть только каркас.

Почему сделано именно так: [DECISIONS.md](DECISIONS.md).

```
браузер ── cookie ──> auth (Better Auth, :3000) ──> Postgres
   │                    │  GET /api/auth/token → JWT на 5 минут
   │                    │  GET /api/auth/jwks  → публичные ключи
   │                    ▼
   └──── JWT ───────> api (Go, :4000): проверяет токен сам, без запроса на каждый вызов

authentik (:9000): IdP клиента, пока ни с чем не связан
```

## Запуск

Нужны Go (версия указана в `apps/api/go.mod`), Node 20+ и Docker.

```bash
make bootstrap
make env            # env.local со случайными секретами
make run_infra      # Postgres на порту 5434, Mailpit и authentik, занимает терминал
make migrate_auth
make run_auth       # http://localhost:3000, занимает терминал
make run_api        # http://localhost:4000, занимает терминал
make smoke          # регистрация → письмо → вход → токен → вызов API
```

На http://localhost:3000 есть страница: вход, сессия, содержимое JWT и вызов `/v1/me`. Если `env.local` создан раньше, перенесите в него новые строки из `env.example`.

Письма auth и authentik никуда не уходят, их ловит Mailpit: http://localhost:8025. После регистрации туда приходит ссылка для подтверждения email, без него войти нельзя. После перезапуска Mailpit письма пропадают.

Первый запуск authentik занимает пару минут. Вход: http://localhost:9000, пользователь `akadmin`, пароль в `env.local`, `AUTHENTIK_BOOTSTRAP_PASSWORD`. Он применяется только при первом запуске.

## Тесты

```bash
make test
```

## Где что лежит

| Что | Где |
| --- | --- |
| Настройка Better Auth, сюда добавляются плагины | `apps/auth/src/auth.ts` |
| Миграции, запускать после каждого нового плагина | `apps/auth/src/migrate.ts` |
| Страница на http://localhost:3000 | `apps/auth/public` |
| Проверка токена | `apps/api/internal/service/token` |
| Защита endpoints | `apps/api/internal/middleware/auth.go` |
| Защищённые endpoints, группа `/v1` | `apps/api/cmd/api/main.go` |
| Отправка писем | `apps/auth/src/mail.ts` |
| Postgres, Mailpit и authentik | `docker-compose.yml` |

## Потоки

- [ ] Регистрация IdP
- [ ] Вход через OIDC
- [ ] Вход через SAML из приложения
- [ ] Вход через SAML из портала IdP
- [ ] Сопоставление с пользователем
- [ ] Создание через SCIM и первый вход
- [ ] Группы и роли
- [ ] Отключение
- [ ] Единый выход в SAML
