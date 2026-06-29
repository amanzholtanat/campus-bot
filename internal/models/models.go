package models

import (
	"database/sql"
	"time"
)

type User struct {
	ID         int64
	TelegramID int64
	Username   string
	SchoolNick string
	CreatedAt  time.Time
}

type Session struct {
	ID        int64
	UserID    int64
	ArrivedAt sql.NullTime
	LeftAt    sql.NullTime
	CreatedAt time.Time
}

// Duration возвращает фактическое время в кампусе за сессию (0 если нет обоих меток)
func (s *Session) Duration() time.Duration {
	if !s.ArrivedAt.Valid || !s.LeftAt.Valid {
		return 0
	}
	return s.LeftAt.Time.Sub(s.ArrivedAt.Time)
}
