package db

import (
	"campus-bot/internal/models"
	"database/sql"
	"time"
)

// ─── Users ────────────────────────────────────────────────────────────────────

// UpsertUser создаёт или обновляет пользователя, возвращает его данные.
// Намеренно НЕ обновляет school_nick — он задаётся только при регистрации.
func UpsertUser(db *sql.DB, telegramID int64, username string) (*models.User, error) {
	u := &models.User{}
	err := db.QueryRow(`
		INSERT INTO users (telegram_id, username)
		VALUES ($1, $2)
		ON CONFLICT (telegram_id) DO UPDATE SET username = EXCLUDED.username
		RETURNING id, telegram_id, username, COALESCE(school_nick,''), created_at`,
		telegramID, username,
	).Scan(&u.ID, &u.TelegramID, &u.Username, &u.SchoolNick, &u.CreatedAt)
	return u, err
}

func GetUserByTelegramID(db *sql.DB, telegramID int64) (*models.User, error) {
	u := &models.User{}
	err := db.QueryRow(`
		SELECT id, telegram_id, username, COALESCE(school_nick,''), created_at
		FROM users WHERE telegram_id = $1`, telegramID,
	).Scan(&u.ID, &u.TelegramID, &u.Username, &u.SchoolNick, &u.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return u, err
}

func SetSchoolNick(db *sql.DB, telegramID int64, nick string) error {
	_, err := db.Exec(`UPDATE users SET school_nick=$1 WHERE telegram_id=$2`, nick, telegramID)
	return err
}

// ─── Registration ─────────────────────────────────────────────────────────────

// IsLoginAllowed проверяет, есть ли логин в таблице allowed_logins.
func IsLoginAllowed(db *sql.DB, login string) (bool, error) {
	var count int
	err := db.QueryRow(`
		SELECT COUNT(*) FROM allowed_logins WHERE login = $1`, login,
	).Scan(&count)
	return count > 0, err
}

// IsLoginTaken проверяет, привязан ли логин уже к другому пользователю.
func IsLoginTaken(db *sql.DB, login string) (bool, error) {
	var count int
	err := db.QueryRow(`
		SELECT COUNT(*) FROM users WHERE school_nick = $1`, login,
	).Scan(&count)
	return count > 0, err
}

// RegisterUser привязывает логин платформы к telegram-пользователю.
func RegisterUser(db *sql.DB, telegramID int64, login string) error {
	_, err := db.Exec(`
		UPDATE users SET school_nick = $1 WHERE telegram_id = $2`,
		login, telegramID,
	)
	return err
}

// FindUserByLogin возвращает пользователя по логину платформы (nil если не найден).
func FindUserByLogin(db *sql.DB, login string) (*models.User, error) {
	u := &models.User{}
	err := db.QueryRow(`
		SELECT id, telegram_id, username, COALESCE(school_nick,''), created_at
		FROM users WHERE school_nick = $1`, login,
	).Scan(&u.ID, &u.TelegramID, &u.Username, &u.SchoolNick, &u.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return u, nil
}

// ─── Sessions ─────────────────────────────────────────────────────────────────

// OpenSession создаёт новую сессию с временем прихода = arrivedAt
func OpenSession(db *sql.DB, userID int64, arrivedAt time.Time) (*models.Session, error) {
	s := &models.Session{}
	err := db.QueryRow(`
		INSERT INTO sessions (user_id, arrived_at)
		VALUES ($1, $2)
		RETURNING id, user_id, arrived_at, left_at, created_at`,
		userID, arrivedAt,
	).Scan(&s.ID, &s.UserID, &s.ArrivedAt, &s.LeftAt, &s.CreatedAt)
	return s, err
}

// CloseSession закрывает последнюю открытую сессию пользователя
func CloseSession(db *sql.DB, userID int64, leftAt time.Time) (bool, error) {
	res, err := db.Exec(`
		UPDATE sessions SET left_at = $1
		WHERE id = (
			SELECT id FROM sessions
			WHERE user_id = $2 AND left_at IS NULL
			ORDER BY arrived_at DESC LIMIT 1
		)`, leftAt, userID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// GetOpenSessionArrive возвращает время прихода открытой сессии (nil если нет)
func GetOpenSessionArrive(db *sql.DB, userID int64) (*time.Time, error) {
	var t time.Time
	err := db.QueryRow(`
		SELECT arrived_at FROM sessions
		WHERE user_id=$1 AND left_at IS NULL AND arrived_at IS NOT NULL
		ORDER BY arrived_at DESC LIMIT 1`, userID).Scan(&t)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// HasOpenSession проверяет, есть ли незакрытая сессия
func HasOpenSession(db *sql.DB, userID int64) (bool, error) {
	var count int
	err := db.QueryRow(`
		SELECT COUNT(*) FROM sessions
		WHERE user_id=$1 AND left_at IS NULL`, userID).Scan(&count)
	return count > 0, err
}

// InsertClosedSession вставляет готовую закрытую сессию (для «забытого» времени).
func InsertClosedSession(db *sql.DB, userID int64, arrivedAt, leftAt time.Time) error {
	_, err := db.Exec(`
		INSERT INTO sessions (user_id, arrived_at, left_at)
		VALUES ($1, $2, $3)`,
		userID, arrivedAt, leftAt,
	)
	return err
}

// OverlappingSession содержит данные о пересекающейся сессии
type OverlappingSession struct {
	ArrivedAt time.Time
	LeftAt    time.Time
}

// FindSessionContaining проверяет, попадает ли точка t внутрь уже закрытой сессии.
func FindSessionContaining(db *sql.DB, userID int64, t time.Time) (*OverlappingSession, error) {
	row := db.QueryRow(`
		SELECT arrived_at, left_at FROM sessions
		WHERE user_id = $1
		  AND arrived_at IS NOT NULL
		  AND left_at IS NOT NULL
		  AND left_at > arrived_at
		  AND arrived_at <= $2
		  AND left_at > $2
		ORDER BY arrived_at
		LIMIT 1`,
		userID, t,
	)
	s := &OverlappingSession{}
	err := row.Scan(&s.ArrivedAt, &s.LeftAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s, nil
}

// FindOverlap возвращает закрытую сессию которая пересекается с интервалом [from, to].
func FindOverlap(db *sql.DB, userID int64, from, to time.Time) (*OverlappingSession, error) {
	row := db.QueryRow(`
		SELECT arrived_at, left_at FROM sessions
		WHERE user_id = $1
		  AND arrived_at IS NOT NULL
		  AND left_at IS NOT NULL
		  AND left_at > arrived_at
		  AND arrived_at < $3
		  AND left_at > $2
		ORDER BY arrived_at
		LIMIT 1`,
		userID, from, to,
	)
	s := &OverlappingSession{}
	err := row.Scan(&s.ArrivedAt, &s.LeftAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s, nil
}

// ─── Statistics ───────────────────────────────────────────────────────────────

// SumDuration суммирует время из закрытых сессий за период [from, to).
func SumDuration(db *sql.DB, userID int64, from, to time.Time) (time.Duration, error) {
	var secs float64
	err := db.QueryRow(`
		SELECT COALESCE(SUM(EXTRACT(EPOCH FROM (
			LEAST(left_at, $3) - GREATEST(arrived_at, $2)
		))), 0)
		FROM sessions
		WHERE user_id=$1
		  AND arrived_at IS NOT NULL
		  AND left_at IS NOT NULL
		  AND left_at > arrived_at
		  AND arrived_at < $3
		  AND left_at > $2`,
		userID, from, to,
	).Scan(&secs)
	return time.Duration(secs) * time.Second, err
}

// CurrentWeekRange возвращает начало и конец текущей недели (пн 00:00 — вс 23:59:59)
func CurrentWeekRange(now time.Time) (time.Time, time.Time) {
	wd := int(now.Weekday())
	if wd == 0 {
		wd = 7
	}
	start := time.Date(now.Year(), now.Month(), now.Day()-wd+1, 0, 0, 0, 0, now.Location())
	end := start.AddDate(0, 0, 7)
	return start, end
}

// PrevWeekRange — прошлая неделя
func PrevWeekRange(now time.Time) (time.Time, time.Time) {
	start, end := CurrentWeekRange(now)
	return start.AddDate(0, 0, -7), end.AddDate(0, 0, -7)
}

// DayRange — текущий день 00:00–24:00
func DayRange(now time.Time) (time.Time, time.Time) {
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	return start, start.AddDate(0, 0, 1)
}
