package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/AmarKhoirudin/waha-go/internal/models"
	_ "modernc.org/sqlite"
)

type AppStore struct {
	db *sql.DB
}

type StoredSession struct {
	Name      string
	Config    *models.SessionConfig
	AutoStart bool
	CreatedAt int64
	UpdatedAt int64
}

func Open(dataDir string) (*AppStore, error) {
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	dbPath := filepath.Join(dataDir, "waha_app.db")
	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)", dbPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1) // SQLite single-writer safety

	s := &AppStore{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *AppStore) Close() error {
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

func (s *AppStore) migrate() error {
	schema := `
	CREATE TABLE IF NOT EXISTS sessions (
		name TEXT PRIMARY KEY,
		config_json TEXT NOT NULL DEFAULT '{}',
		auto_start INTEGER NOT NULL DEFAULT 1,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	);

	CREATE TABLE IF NOT EXISTS chats (
		session TEXT NOT NULL,
		chat_id TEXT NOT NULL,
		name TEXT NOT NULL DEFAULT '',
		unread_count INTEGER NOT NULL DEFAULT 0,
		archived INTEGER NOT NULL DEFAULT 0,
		pinned INTEGER NOT NULL DEFAULT 0,
		last_timestamp INTEGER NOT NULL DEFAULT 0,
		last_message_json TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (session, chat_id)
	);
	CREATE INDEX IF NOT EXISTS idx_chats_session_ts ON chats(session, last_timestamp DESC);

	CREATE TABLE IF NOT EXISTS messages (
		session TEXT NOT NULL,
		message_id TEXT NOT NULL,
		chat_id TEXT NOT NULL,
		from_me INTEGER NOT NULL DEFAULT 0,
		timestamp INTEGER NOT NULL,
		body TEXT NOT NULL DEFAULT '',
		ack INTEGER NOT NULL DEFAULT 0,
		payload_json TEXT NOT NULL,
		PRIMARY KEY (session, message_id)
	);
	CREATE INDEX IF NOT EXISTS idx_messages_chat_ts ON messages(session, chat_id, timestamp DESC);

	CREATE TABLE IF NOT EXISTS webhook_logs (
		id TEXT PRIMARY KEY,
		session TEXT NOT NULL,
		event TEXT NOT NULL,
		url TEXT NOT NULL,
		status_code INTEGER NOT NULL,
		attempt INTEGER NOT NULL,
		success INTEGER NOT NULL,
		error TEXT NOT NULL DEFAULT '',
		duration_ms INTEGER NOT NULL,
		timestamp INTEGER NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_webhook_logs_ts ON webhook_logs(timestamp DESC);
	`
	_, err := s.db.Exec(schema)
	return err
}

// --- Sessions ---

func (s *AppStore) SaveSession(name string, cfg *models.SessionConfig, autoStart bool) error {
	if cfg == nil {
		cfg = &models.SessionConfig{}
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	auto := 0
	if autoStart {
		auto = 1
	}
	_, err = s.db.Exec(`
		INSERT INTO sessions (name, config_json, auto_start, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(name) DO UPDATE SET
			config_json = excluded.config_json,
			auto_start = excluded.auto_start,
			updated_at = excluded.updated_at
	`, name, string(raw), auto, now, now)
	return err
}

func (s *AppStore) SetSessionAutoStart(name string, autoStart bool) error {
	auto := 0
	if autoStart {
		auto = 1
	}
	_, err := s.db.Exec(`UPDATE sessions SET auto_start = ?, updated_at = ? WHERE name = ?`, auto, time.Now().UnixMilli(), name)
	return err
}

func (s *AppStore) DeleteSession(name string) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE name = ?`, name)
	if err != nil {
		return err
	}
	_, _ = s.db.Exec(`DELETE FROM chats WHERE session = ?`, name)
	_, _ = s.db.Exec(`DELETE FROM messages WHERE session = ?`, name)
	return nil
}

func (s *AppStore) ListSessions() ([]StoredSession, error) {
	rows, err := s.db.Query(`SELECT name, config_json, auto_start, created_at, updated_at FROM sessions ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []StoredSession
	for rows.Next() {
		var item StoredSession
		var raw string
		var auto int
		if err := rows.Scan(&item.Name, &raw, &auto, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		var cfg models.SessionConfig
		_ = json.Unmarshal([]byte(raw), &cfg)
		item.Config = &cfg
		item.AutoStart = auto == 1
		out = append(out, item)
	}
	return out, rows.Err()
}

// --- Messages & Chats ---

func (s *AppStore) SaveMessage(session string, chatID string, chatName string, msg *models.WAMessage) error {
	if msg == nil {
		return nil
	}
	raw, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	fromMe := 0
	if msg.FromMe {
		fromMe = 1
	}
	_, err = s.db.Exec(`
		INSERT INTO messages (session, message_id, chat_id, from_me, timestamp, body, ack, payload_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(session, message_id) DO UPDATE SET
			body = excluded.body,
			ack = excluded.ack,
			payload_json = excluded.payload_json
	`, session, msg.ID, chatID, fromMe, msg.Timestamp, msg.Body, msg.Ack, string(raw))
	if err != nil {
		return err
	}

	unreadIncr := 0
	if !msg.FromMe {
		unreadIncr = 1
	}
	_, err = s.db.Exec(`
		INSERT INTO chats (session, chat_id, name, unread_count, last_timestamp, last_message_json)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(session, chat_id) DO UPDATE SET
			name = CASE WHEN excluded.name != '' THEN excluded.name ELSE chats.name END,
			unread_count = chats.unread_count + ?,
			last_timestamp = MAX(chats.last_timestamp, excluded.last_timestamp),
			last_message_json = CASE WHEN excluded.last_timestamp >= chats.last_timestamp THEN excluded.last_message_json ELSE chats.last_message_json END
	`, session, chatID, chatName, unreadIncr, msg.Timestamp, string(raw), unreadIncr)
	return err
}

func (s *AppStore) UpdateMessageAck(session, messageID string, ack int, ackName string) error {
	var raw string
	err := s.db.QueryRow(`SELECT payload_json FROM messages WHERE session = ? AND message_id = ?`, session, messageID).Scan(&raw)
	if err != nil {
		return nil
	}
	var msg models.WAMessage
	if err := json.Unmarshal([]byte(raw), &msg); err != nil {
		return err
	}
	if ack > msg.Ack {
		msg.Ack = ack
		msg.AckName = ackName
		updated, _ := json.Marshal(msg)
		_, _ = s.db.Exec(`UPDATE messages SET ack = ?, payload_json = ? WHERE session = ? AND message_id = ?`, ack, string(updated), session, messageID)
	}
	return nil
}

func (s *AppStore) GetMessage(session, messageID string) (*models.WAMessage, string, error) {
	var raw, chatID string
	err := s.db.QueryRow(`SELECT chat_id, payload_json FROM messages WHERE session = ? AND message_id = ?`, session, messageID).Scan(&chatID, &raw)
	if err != nil {
		return nil, "", err
	}
	var msg models.WAMessage
	if err := json.Unmarshal([]byte(raw), &msg); err != nil {
		return nil, "", err
	}
	return &msg, chatID, nil
}

func (s *AppStore) ListMessages(session, chatID string, limit, offset int) ([]models.WAMessage, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.db.Query(`
		SELECT payload_json FROM messages
		WHERE session = ? AND chat_id = ?
		ORDER BY timestamp DESC
		LIMIT ? OFFSET ?
	`, session, chatID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.WAMessage, 0)
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var msg models.WAMessage
		if err := json.Unmarshal([]byte(raw), &msg); err == nil {
			out = append(out, msg)
		}
	}
	return out, rows.Err()
}

func (s *AppStore) DeleteMessage(session, chatID, messageID string) error {
	_, err := s.db.Exec(`DELETE FROM messages WHERE session = ? AND chat_id = ? AND message_id = ?`, session, chatID, messageID)
	return err
}

func (s *AppStore) ClearChatMessages(session, chatID string) error {
	_, err := s.db.Exec(`DELETE FROM messages WHERE session = ? AND chat_id = ?`, session, chatID)
	return err
}

func (s *AppStore) DeleteChat(session, chatID string) error {
	_, _ = s.db.Exec(`DELETE FROM messages WHERE session = ? AND chat_id = ?`, session, chatID)
	_, err := s.db.Exec(`DELETE FROM chats WHERE session = ? AND chat_id = ?`, session, chatID)
	return err
}

func (s *AppStore) SetChatFlags(session, chatID string, unread *int, archived *bool, pinned *bool) error {
	sets := []string{}
	args := []any{}
	if unread != nil {
		sets = append(sets, "unread_count = ?")
		args = append(args, *unread)
	}
	if archived != nil {
		v := 0
		if *archived {
			v = 1
		}
		sets = append(sets, "archived = ?")
		args = append(args, v)
	}
	if pinned != nil {
		v := 0
		if *pinned {
			v = 1
		}
		sets = append(sets, "pinned = ?")
		args = append(args, v)
	}
	if len(sets) == 0 {
		return nil
	}
	args = append(args, session, chatID)
	_, err := s.db.Exec(`UPDATE chats SET `+strings.Join(sets, ", ")+` WHERE session = ? AND chat_id = ?`, args...)
	return err
}

func (s *AppStore) ListChats(session string, limit, offset int) ([]models.ChatSummary, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.db.Query(`
		SELECT chat_id, name, unread_count, archived, pinned, last_timestamp, last_message_json
		FROM chats
		WHERE session = ?
		ORDER BY pinned DESC, last_timestamp DESC
		LIMIT ? OFFSET ?
	`, session, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.ChatSummary, 0)
	for rows.Next() {
		var c models.ChatSummary
		var arch, pin int
		var lastRaw string
		if err := rows.Scan(&c.ID, &c.Name, &c.UnreadCount, &arch, &pin, &c.Timestamp, &lastRaw); err != nil {
			return nil, err
		}
		c.Archived = arch == 1
		c.Pinned = pin == 1
		if lastRaw != "" {
			var lm models.WAMessage
			if err := json.Unmarshal([]byte(lastRaw), &lm); err == nil {
				c.LastMessage = &lm
			}
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// --- Webhook Logs ---

func (s *AppStore) SaveWebhookLog(entry models.WebhookDeliveryLog) error {
	ok := 0
	if entry.Success {
		ok = 1
	}
	_, err := s.db.Exec(`
		INSERT OR REPLACE INTO webhook_logs
			(id, session, event, url, status_code, attempt, success, error, duration_ms, timestamp)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, entry.ID, entry.Session, entry.Event, entry.URL, entry.StatusCode, entry.Attempt, ok, entry.Error, entry.DurationMs, entry.Timestamp)
	// Keep table bounded to latest 1000 logs
	_, _ = s.db.Exec(`DELETE FROM webhook_logs WHERE id NOT IN (SELECT id FROM webhook_logs ORDER BY timestamp DESC LIMIT 1000)`)
	return err
}

func (s *AppStore) ListWebhookLogs(session string, limit int) ([]models.WebhookDeliveryLog, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	var (
		rows *sql.Rows
		err  error
	)
	if session != "" && session != "*" {
		rows, err = s.db.Query(`
			SELECT id, session, event, url, status_code, attempt, success, error, duration_ms, timestamp
			FROM webhook_logs WHERE session = ? ORDER BY timestamp DESC LIMIT ?
		`, session, limit)
	} else {
		rows, err = s.db.Query(`
			SELECT id, session, event, url, status_code, attempt, success, error, duration_ms, timestamp
			FROM webhook_logs ORDER BY timestamp DESC LIMIT ?
		`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.WebhookDeliveryLog, 0)
	for rows.Next() {
		var l models.WebhookDeliveryLog
		var ok int
		if err := rows.Scan(&l.ID, &l.Session, &l.Event, &l.URL, &l.StatusCode, &l.Attempt, &ok, &l.Error, &l.DurationMs, &l.Timestamp); err != nil {
			return nil, err
		}
		l.Success = ok == 1
		out = append(out, l)
	}
	return out, rows.Err()
}
