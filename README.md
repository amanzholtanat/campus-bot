# Campus Bot 🏫

Telegram-бот для учёта времени в кампусе школы программирования.

## Стек
- **Go 1.22**
- **PostgreSQL**
- **go-telegram-bot-api v5**
- **Деплой:** Railway.com

---

## Быстрый старт (локально)

### 1. Создай бота
Напиши [@BotFather](https://t.me/BotFather) → `/newbot` → скопируй токен.

### 2. Создай БД
```bash
psql -U postgres -c "CREATE DATABASE campus_bot;"
psql -U postgres -d campus_bot -f migrations/001_init.sql
```

### 3. Настрой окружение
```bash
cp .env.example .env
# Вставь свой BOT_TOKEN и данные БД
```

### 4. Запусти
```bash
go mod tidy
go run ./cmd/bot
```

---

## Деплой на Railway

1. Создай новый проект на [railway.com](https://railway.com)
2. Добавь **PostgreSQL** сервис → Railway даст переменную `DATABASE_URL` автоматически
3. Добавь **GitHub репо** (или задеплой через CLI: `railway up`)
4. В переменных окружения добавь `BOT_TOKEN`
5. В PostgreSQL-сервисе выполни миграцию:
   ```bash
   railway run psql $DATABASE_URL -f migrations/001_init.sql
   ```

---

## Структура проекта

```
campus-bot/
├── cmd/bot/
│   └── main.go              # точка входа
├── internal/
│   ├── bot/
│   │   └── handlers.go      # вся логика бота
│   └── db/
│       ├── db.go            # подключение к БД
│       └── repository.go    # запросы к БД
├── migrations/
│   └── 001_init.sql         # схема БД
├── .env.example
├── Dockerfile
└── README.md
```

---

## Функции

| Кнопка | Действие |
|--------|----------|
| ✅ Пришёл | Открывает сессию с текущим временем |
| 🚪 Ушёл | Закрывает сессию, показывает итог за день |
| ⏰ Примерное время прихода | Сохраняет планируемое время |
| 🕐 Примерное время ухода | Сохраняет планируемое время |
| 📊 Статистика | Выбор: сегодня / эта неделя / прошлая неделя |

---

## Планируемые улучшения
- [ ] Поиск одногруппника по @username или нику школы
- [ ] Установка ника платформы школы (`/setnick <ник>`)
- [ ] Топ недели среди одногруппников
- [ ] Напоминания ("ты ещё в кампусе?")
