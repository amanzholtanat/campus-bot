package bot

import (
	"campus-bot/internal/db"
	"database/sql"
	"fmt"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// Часовой пояс кампуса — поменяй при необходимости
const campusTZ = "Asia/Almaty"

var loc *time.Location

func init() {
	var err error
	loc, err = time.LoadLocation(campusTZ)
	if err != nil {
		loc = time.UTC
	}
}

func now() time.Time { return time.Now().In(loc) }

// ─── Клавиатуры ───────────────────────────────────────────────────────────────

func mainKeyboard() tgbotapi.ReplyKeyboardMarkup {
	return tgbotapi.NewReplyKeyboard(
		tgbotapi.NewKeyboardButtonRow(
			tgbotapi.NewKeyboardButton("✅ Пришёл"),
			tgbotapi.NewKeyboardButton("🚪 Ушёл"),
		),
		tgbotapi.NewKeyboardButtonRow(
			tgbotapi.NewKeyboardButton("📝 Добавить забытое время"),
		),
		tgbotapi.NewKeyboardButtonRow(
			tgbotapi.NewKeyboardButton("🔍 Найти участника"),
			tgbotapi.NewKeyboardButton("📊 Статистика"),
		),
	)
}

func statsKeyboard() tgbotapi.InlineKeyboardMarkup {
	return tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("📅 Сегодня", "stats_day"),
			tgbotapi.NewInlineKeyboardButtonData("📆 Эта неделя", "stats_week"),
			tgbotapi.NewInlineKeyboardButtonData("🗓 Прошлая неделя", "stats_prev_week"),
		),
	)
}

// ─── Handle Update ────────────────────────────────────────────────────────────

// userStates хранит состояния ожидания ввода (ключ — telegramID)
var userStates = map[int64]string{}

func HandleUpdate(bot *tgbotapi.BotAPI, database *sql.DB, update tgbotapi.Update) {
	// Callback-кнопки (статистика)
	if update.CallbackQuery != nil {
		handleCallback(bot, database, update.CallbackQuery)
		return
	}

	if update.Message == nil {
		return
	}

	msg := update.Message
	chatID := msg.Chat.ID
	telegramID := msg.From.ID
	username := msg.From.UserName

	// Создаём/обновляем запись пользователя в БД
	user, err := db.UpsertUser(database, telegramID, username)
	if err != nil {
		reply(bot, chatID, "⚠️ Ошибка базы данных. Попробуй позже.")
		return
	}

	// Если пользователь ещё не зарегистрировал логин платформы
	if user.SchoolNick == "" {
		if state, ok := userStates[telegramID]; ok && state == "register" {
			handleRegisterInput(bot, database, msg)
			return
		}
		handleNotRegistered(bot, msg)
		return
	}

	// Пользователь зарегистрирован — обрабатываем стейты ввода
	if state, ok := userStates[telegramID]; ok {
		switch state {
		case "forgotten":
			handleForgottenInput(bot, database, msg, user.ID)
		case "find_user":
			handleFindUserInput(bot, database, msg)
		}
		return
	}

	text := strings.TrimSpace(msg.Text)

	switch text {
	case "/start":
		handleStart(bot, msg)

	case "✅ Пришёл":
		handleArrive(bot, database, chatID, user.ID)

	case "🚪 Ушёл":
		handleLeave(bot, database, chatID, user.ID)

	case "📝 Добавить забытое время":
		userStates[telegramID] = "forgotten"
		reply(bot, chatID,
			"Введи интервал забытого времени в формате:\n"+
				"*ДД.ММ ЧЧ:ММ - ДД.ММ ЧЧ:ММ*\n\n"+
				"Примеры:\n"+
				"• `28.06 09:00 - 28.06 18:30`\n"+
				"• `28.06 23:50 - 29.06 02:00`\n\n"+
				"_Оба момента должны быть в прошлом._")

	case "🔍 Найти участника":
		userStates[telegramID] = "find_user"
		reply(bot, chatID, "Введи логин участника с платформы:")

	case "📊 Статистика":
		m := tgbotapi.NewMessage(chatID, "Выбери период:")
		m.ReplyMarkup = statsKeyboard()
		bot.Send(m)

	default:
		reply(bot, chatID, "Используй кнопки меню 👇")
	}
}

// ─── Регистрация ──────────────────────────────────────────────────────────────

func handleNotRegistered(bot *tgbotapi.BotAPI, msg *tgbotapi.Message) {
	telegramID := msg.From.ID
	chatID := msg.Chat.ID
	userStates[telegramID] = "register"
	reply(bot, chatID,
		"👋 Добро пожаловать!\n\n"+
			"Этот бот доступен только участникам платформы.\n"+
			"Введи свой логин с обучающей платформы для регистрации:")
}

func handleRegisterInput(bot *tgbotapi.BotAPI, database *sql.DB, msg *tgbotapi.Message) {
	telegramID := msg.From.ID
	chatID := msg.Chat.ID
	login := strings.TrimSpace(msg.Text)

	if login == "" {
		reply(bot, chatID, "❌ Логин не может быть пустым. Попробуй ещё раз:")
		return
	}

	allowed, err := db.IsLoginAllowed(database, login)
	if err != nil {
		reply(bot, chatID, "⚠️ Ошибка БД. Попробуй позже.")
		return
	}
	if !allowed {
		reply(bot, chatID,
			"❌ Логин *"+login+"* не найден в списке участников.\n"+
				"Проверь правильность написания и попробуй ещё раз:")
		return
	}

	taken, err := db.IsLoginTaken(database, login)
	if err != nil {
		reply(bot, chatID, "⚠️ Ошибка БД. Попробуй позже.")
		return
	}
	if taken {
		reply(bot, chatID,
			"❌ Логин *"+login+"* уже привязан к другому аккаунту.\n"+
				"Если это ошибка — обратись к администратору.")
		return
	}

	if err := db.RegisterUser(database, telegramID, login); err != nil {
		reply(bot, chatID, "⚠️ Не удалось зарегистрировать. Попробуй позже.")
		return
	}

	delete(userStates, telegramID)

	m := tgbotapi.NewMessage(chatID,
		"✅ Успешно зарегистрирован как *"+login+"*!\n\n"+
			"Теперь ты можешь пользоваться ботом 👇")
	m.ParseMode = "Markdown"
	m.ReplyMarkup = mainKeyboard()
	bot.Send(m)
}

// ─── Поиск участника ──────────────────────────────────────────────────────────

func handleFindUserInput(bot *tgbotapi.BotAPI, database *sql.DB, msg *tgbotapi.Message) {
	telegramID := msg.From.ID
	chatID := msg.Chat.ID
	delete(userStates, telegramID)

	login := strings.TrimSpace(msg.Text)
	if login == "" {
		reply(bot, chatID, "❌ Логин не может быть пустым.")
		return
	}

	result, err := db.FindUserByLogin(database, login)
	if err != nil {
		reply(bot, chatID, "⚠️ Ошибка БД. Попробуй позже.")
		return
	}
	if result == nil {
		reply(bot, chatID, fmt.Sprintf(
			"❌ Участник с логином *%s* не найден или ещё не зарегистрировался в боте.",
			login,
		))
		return
	}

	// Формируем ответ: если есть username — показываем @ник, иначе только имя
	var contact string
	if result.Username != "" {
		contact = "@" + result.Username
	} else {
		contact = fmt.Sprintf("(нет Telegram username, Telegram ID: `%d`)", result.TelegramID)
	}

	reply(bot, chatID, fmt.Sprintf(
		"👤 *%s*\nTelegram: %s",
		login, contact,
	))
}

// ─── Основные хендлеры ────────────────────────────────────────────────────────

func handleStart(bot *tgbotapi.BotAPI, msg *tgbotapi.Message) {
	name := msg.From.FirstName
	text := fmt.Sprintf(
		"Привет, *%s*! 👋\n\nЯ помогу тебе считать время в кампусе.\n\n"+
			"• Нажми *✅ Пришёл* когда заходишь\n"+
			"• Нажми *🚪 Ушёл* когда выходишь\n"+
			"• *📝 Добавить забытое время* — если забыл отметить приход/уход\n"+
			"• *🔍 Найти участника* — найти Telegram одногруппника по логину\n"+
			"• Статистика покажет суммарное время за день и неделю",
		name,
	)
	m := tgbotapi.NewMessage(msg.Chat.ID, text)
	m.ParseMode = "Markdown"
	m.ReplyMarkup = mainKeyboard()
	bot.Send(m)
}

func handleArrive(bot *tgbotapi.BotAPI, database *sql.DB, chatID int64, userID int64) {
	open, err := db.HasOpenSession(database, userID)
	if err != nil {
		reply(bot, chatID, "⚠️ Ошибка БД.")
		return
	}
	if open {
		reply(bot, chatID, "⚠️ Ты уже отметил приход! Сначала нажми *🚪 Ушёл*.")
		return
	}
	t := now()
	_, err = db.OpenSession(database, userID, t)
	if err != nil {
		reply(bot, chatID, "⚠️ Не удалось сохранить приход.")
		return
	}
	reply(bot, chatID, fmt.Sprintf("✅ Приход отмечен: *%s*", t.Format("15:04")))
}

func handleLeave(bot *tgbotapi.BotAPI, database *sql.DB, chatID int64, userID int64) {
	t := now()
	closed, err := db.CloseSession(database, userID, t)
	if err != nil {
		reply(bot, chatID, "⚠️ Ошибка БД.")
		return
	}
	if !closed {
		reply(bot, chatID, "⚠️ Нет открытой сессии. Сначала нажми *✅ Пришёл*.")
		return
	}
	from, to := db.DayRange(t)
	dur, _ := db.SumDuration(database, userID, from, to)
	reply(bot, chatID, fmt.Sprintf(
		"🚪 Уход отмечен: *%s*\n📊 Итого сегодня: *%s*",
		t.Format("15:04"), formatDuration(dur),
	))
}

func handleForgottenInput(bot *tgbotapi.BotAPI, database *sql.DB, msg *tgbotapi.Message, userID int64) {
	telegramID := msg.From.ID
	chatID := msg.Chat.ID
	delete(userStates, telegramID)

	parts := strings.SplitN(msg.Text, " - ", 2)
	if len(parts) != 2 {
		reply(bot, chatID,
			"❌ Неверный формат. Используй:\n"+
				"*ДД.ММ ЧЧ:ММ - ДД.ММ ЧЧ:ММ*\n"+
				"Например: `28.06 09:00 - 28.06 18:30`")
		return
	}

	arrivedAt, err := parseDateTime(strings.TrimSpace(parts[0]))
	if err != nil {
		reply(bot, chatID,
			"❌ Неверный формат времени прихода.\n"+
				"Используй: *ДД.ММ ЧЧ:ММ* (например `28.06 09:00`)")
		return
	}

	leftAt, err := parseDateTime(strings.TrimSpace(parts[1]))
	if err != nil {
		reply(bot, chatID,
			"❌ Неверный формат времени ухода.\n"+
				"Используй: *ДД.ММ ЧЧ:ММ* (например `28.06 18:30`)")
		return
	}

	n := now()

	if arrivedAt.After(n) {
		reply(bot, chatID, fmt.Sprintf(
			"❌ Время прихода (*%s*) не может быть в будущем.\nСейчас: *%s*",
			arrivedAt.Format("02.01 15:04"), n.Format("02.01 15:04"),
		))
		return
	}
	if leftAt.After(n) {
		reply(bot, chatID, fmt.Sprintf(
			"❌ Время ухода (*%s*) не может быть в будущем.\nСейчас: *%s*",
			leftAt.Format("02.01 15:04"), n.Format("02.01 15:04"),
		))
		return
	}

	if !leftAt.After(arrivedAt) {
		reply(bot, chatID, fmt.Sprintf(
			"❌ Время ухода (*%s*) должно быть позже времени прихода (*%s*).",
			leftAt.Format("02.01 15:04"), arrivedAt.Format("02.01 15:04"),
		))
		return
	}

	overlap, err := db.FindOverlap(database, userID, arrivedAt, leftAt)
	if err != nil {
		reply(bot, chatID, "⚠️ Ошибка БД.")
		return
	}
	if overlap != nil {
		reply(bot, chatID, fmt.Sprintf(
			"❌ Интервал пересекается с существующей сессией:\n*%s – %s*\nУкажи другой интервал.",
			overlap.ArrivedAt.In(loc).Format("02.01 15:04"),
			overlap.LeftAt.In(loc).Format("02.01 15:04"),
		))
		return
	}

	openArrive, err := db.GetOpenSessionArrive(database, userID)
	if err != nil {
		reply(bot, chatID, "⚠️ Ошибка БД.")
		return
	}
	if openArrive != nil && openArrive.Before(leftAt) && openArrive.After(arrivedAt) {
		reply(bot, chatID, fmt.Sprintf(
			"❌ Внутри этого интервала есть незакрытая сессия (приход: *%s*).\n"+
				"Сначала закрой её кнопкой *🚪 Ушёл*.",
			openArrive.In(loc).Format("02.01 15:04"),
		))
		return
	}

	if err := db.InsertClosedSession(database, userID, arrivedAt, leftAt); err != nil {
		reply(bot, chatID, "⚠️ Не удалось сохранить интервал.")
		return
	}

	dur := leftAt.Sub(arrivedAt)
	reply(bot, chatID, fmt.Sprintf(
		"📝 Записано: *%s – %s*\nДлительность: *%s*",
		arrivedAt.Format("02.01 15:04"),
		leftAt.Format("02.01 15:04"),
		formatDuration(dur),
	))
}

func handleCallback(bot *tgbotapi.BotAPI, database *sql.DB, cb *tgbotapi.CallbackQuery) {
	chatID := cb.Message.Chat.ID
	telegramID := cb.From.ID

	user, err := db.GetUserByTelegramID(database, telegramID)
	if err != nil || user == nil {
		bot.Request(tgbotapi.NewCallback(cb.ID, ""))
		return
	}

	if user.SchoolNick == "" {
		bot.Request(tgbotapi.NewCallback(cb.ID, ""))
		return
	}

	t := now()
	var from, to time.Time
	var label string

	switch cb.Data {
	case "stats_day":
		from, to = db.DayRange(t)
		label = "Сегодня"
	case "stats_week":
		from, to = db.CurrentWeekRange(t)
		label = "Эта неделя"
	case "stats_prev_week":
		from, to = db.PrevWeekRange(t)
		label = "Прошлая неделя"
	default:
		bot.Request(tgbotapi.NewCallback(cb.ID, ""))
		return
	}

	dur, err := db.SumDuration(database, user.ID, from, to)
	bot.Request(tgbotapi.NewCallback(cb.ID, ""))

	if err != nil {
		reply(bot, chatID, "⚠️ Ошибка при получении статистики.")
		return
	}

	text := fmt.Sprintf("📊 *%s*\nВремя в кампусе: *%s*\nПериод: %s – %s",
		label,
		formatDuration(dur),
		from.Format("02.01 15:04"),
		to.Add(-time.Second).Format("02.01 15:04"),
	)
	reply(bot, chatID, text)
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

func reply(bot *tgbotapi.BotAPI, chatID int64, text string) {
	m := tgbotapi.NewMessage(chatID, text)
	m.ParseMode = "Markdown"
	bot.Send(m)
}

func parseDateTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	n := now()

	if t, err := time.ParseInLocation("02.01 15:04", s, loc); err == nil {
		return time.Date(n.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, loc), nil
	}

	if t, err := time.ParseInLocation("15:04", s, loc); err == nil {
		return time.Date(n.Year(), n.Month(), n.Day(), t.Hour(), t.Minute(), 0, 0, loc), nil
	}

	return time.Time{}, fmt.Errorf("неверный формат времени: %q", s)
}

func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	return fmt.Sprintf("%dч %dмин", h, m)
}
