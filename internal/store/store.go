package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

type Store struct {
	db *sql.DB
}

type RoomRecord struct {
	ID             string
	Code           string
	HostGuestID    string
	RoomPasswordH  string
	CreatedAt      time.Time
	ClosedAt       sql.NullTime
	LastActivityAt time.Time
}

type MemberRecord struct {
	ID          string
	RoomID      string
	GuestID     string
	DisplayName string
	JoinedAt    time.Time
	LeftAt      sql.NullTime
	JoinOrder   int
}

type MessageRecord struct {
	ID        string
	RoomID    string
	GuestID   string
	Body      string
	Type      string
	Meta      map[string]any
	CreatedAt time.Time
}

type AttachmentRecord struct {
	ID        string
	MessageID string
	URL       string
	MimeType  string
	SizeBytes int64
	CreatedAt time.Time
}

func New(dsn string) (*Store, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(30)
	db.SetMaxIdleConns(30)
	db.SetConnMaxLifetime(30 * time.Minute)
	if err := db.Ping(); err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) CreateRoom(ctx context.Context, rr RoomRecord) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO rooms (id, code, host_guest_id, room_password_hash, created_at, last_activity_at)
		VALUES ($1,$2,$3,$4,$5,$6)
	`, rr.ID, rr.Code, rr.HostGuestID, rr.RoomPasswordH, rr.CreatedAt, rr.LastActivityAt)
	return err
}

func (s *Store) GetRoomByCode(ctx context.Context, code string) (RoomRecord, error) {
	var rr RoomRecord
	err := s.db.QueryRowContext(ctx, `
		SELECT id, code, host_guest_id, room_password_hash, created_at, closed_at, last_activity_at
		FROM rooms WHERE code=$1
	`, code).Scan(&rr.ID, &rr.Code, &rr.HostGuestID, &rr.RoomPasswordH, &rr.CreatedAt, &rr.ClosedAt, &rr.LastActivityAt)
	if err != nil {
		return rr, err
	}
	return rr, nil
}

func (s *Store) TouchRoom(ctx context.Context, roomID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE rooms SET last_activity_at=NOW() WHERE id=$1`, roomID)
	return err
}

func (s *Store) CloseRoom(ctx context.Context, roomID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE rooms SET closed_at=NOW() WHERE id=$1`, roomID)
	return err
}

func (s *Store) AddMember(ctx context.Context, mr MemberRecord) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO room_members (id, room_id, guest_id, display_name, joined_at, join_order)
		VALUES ($1,$2,$3,$4,$5,$6)
	`, mr.ID, mr.RoomID, mr.GuestID, mr.DisplayName, mr.JoinedAt, mr.JoinOrder)
	return err
}

func (s *Store) LeaveMember(ctx context.Context, memberID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE room_members SET left_at=NOW() WHERE id=$1`, memberID)
	return err
}

func (s *Store) SaveMessage(ctx context.Context, msg MessageRecord) error {
	metaBytes, _ := json.Marshal(msg.Meta)
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO messages (id, room_id, guest_id, body, type, meta, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
	`, msg.ID, msg.RoomID, msg.GuestID, msg.Body, msg.Type, metaBytes, msg.CreatedAt)
	return err
}

func (s *Store) SaveAttachment(ctx context.Context, att AttachmentRecord) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO message_attachments (id, message_id, url, mime_type, size_bytes, created_at)
		VALUES ($1,$2,$3,$4,$5,$6)
	`, att.ID, att.MessageID, att.URL, att.MimeType, att.SizeBytes, att.CreatedAt)
	return err
}

func (s *Store) AddRoomEvent(ctx context.Context, roomID, eventType string, payload map[string]any) error {
	bytes, _ := json.Marshal(payload)
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO room_events (id, room_id, event_type, payload, created_at)
		VALUES (gen_random_uuid(),$1,$2,$3,NOW())
	`, roomID, eventType, bytes)
	if err != nil {
		return fmt.Errorf("insert room event: %w", err)
	}
	return nil
}
