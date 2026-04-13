package room

import (
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrRoomNotFound     = errors.New("room not found")
	ErrWrongRoomPass    = errors.New("wrong room password")
	ErrNotHost          = errors.New("only host can close room")
	ErrMemberNotFound   = errors.New("member not found")
	ErrAlreadyClosed    = errors.New("room already closed")
	ErrRoomCodeConflict = errors.New("room code conflict")
	ErrRoomFull         = errors.New("room is full")
)

const MaxMembers = 10

type ActiveRoom struct {
	ID            string
	Code          string
	RoomPassHash  string
	RoomPassPlain string
	HostGuestID   string
	CreatedAt     time.Time
	ClosedAt      *time.Time
	Members       map[string]*Member
	JoinCounter   int
	NextEventSeq  int64
}

type Member struct {
	MemberID       string     `json:"member_id"`
	GuestID        string     `json:"guest_id"`
	DisplayName    string     `json:"display_name"`
	JoinOrder      int        `json:"join_order"`
	Connected      bool       `json:"connected"`
	DisconnectedAt *time.Time `json:"disconnected_at,omitempty"`
}

type Manager struct {
	mu          sync.RWMutex
	roomsByCode map[string]*ActiveRoom
	gracePeriod time.Duration
}

func NewManager(gracePeriod time.Duration) *Manager {
	return &Manager{roomsByCode: make(map[string]*ActiveRoom), gracePeriod: gracePeriod}
}

func HashRoomPassword(roomPass string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(roomPass), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func (m *Manager) CreateRoom(displayName, roomPass string) (*ActiveRoom, *Member, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	code := generateCode()
	if _, exists := m.roomsByCode[code]; exists {
		return nil, nil, ErrRoomCodeConflict
	}
	passHash, err := HashRoomPassword(roomPass)
	if err != nil {
		return nil, nil, err
	}
	guestID := uuid.NewString()
	memberID := uuid.NewString()
	now := time.Now().UTC()
	room := &ActiveRoom{
		ID:            uuid.NewString(),
		Code:          code,
		RoomPassHash:  passHash,
		RoomPassPlain: roomPass,
		HostGuestID:   guestID,
		CreatedAt:     now,
		Members:       make(map[string]*Member),
		JoinCounter:   1,
		NextEventSeq:  1,
	}
	member := &Member{MemberID: memberID, GuestID: guestID, DisplayName: sanitizeName(displayName), JoinOrder: 1, Connected: true}
	room.Members[member.GuestID] = member
	m.roomsByCode[code] = room
	return room, member, nil
}

func (m *Manager) JoinRoom(code, displayName, roomPass string) (*ActiveRoom, *Member, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	room, ok := m.roomsByCode[strings.ToUpper(code)]
	if !ok {
		return nil, nil, ErrRoomNotFound
	}
	if room.ClosedAt != nil {
		return nil, nil, ErrAlreadyClosed
	}
	if bcrypt.CompareHashAndPassword([]byte(room.RoomPassHash), []byte(roomPass)) != nil {
		return nil, nil, ErrWrongRoomPass
	}
	if len(room.Members) >= MaxMembers {
		return nil, nil, ErrRoomFull
	}
	room.JoinCounter++
	member := &Member{
		MemberID:    uuid.NewString(),
		GuestID:     uuid.NewString(),
		DisplayName: sanitizeName(displayName),
		JoinOrder:   room.JoinCounter,
		Connected:   true,
	}
	room.Members[member.GuestID] = member
	return room, member, nil
}

func (m *Manager) MarkDisconnected(code, guestID string) (*ActiveRoom, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	room, ok := m.roomsByCode[strings.ToUpper(code)]
	if !ok {
		return nil, false, ErrRoomNotFound
	}
	member, ok := room.Members[guestID]
	if !ok {
		return nil, false, ErrMemberNotFound
	}
	now := time.Now().UTC()
	member.Connected = false
	member.DisconnectedAt = &now
	return room, len(room.Members) == 0, nil
}

func (m *Manager) Reconnect(code, guestID string) (*ActiveRoom, *Member, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	room, ok := m.roomsByCode[strings.ToUpper(code)]
	if !ok {
		return nil, nil, ErrRoomNotFound
	}
	member, ok := room.Members[guestID]
	if !ok {
		return nil, nil, ErrMemberNotFound
	}
	member.Connected = true
	member.DisconnectedAt = nil
	return room, member, nil
}

func (m *Manager) LeaveNow(code, guestID string) (*ActiveRoom, bool, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	room, ok := m.roomsByCode[strings.ToUpper(code)]
	if !ok {
		return nil, false, false, ErrRoomNotFound
	}
	member, ok := room.Members[guestID]
	if !ok {
		return nil, false, false, ErrMemberNotFound
	}
	wasHost := member.GuestID == room.HostGuestID
	delete(room.Members, guestID)
	isEmpty := len(room.Members) == 0
	if isEmpty {
		now := time.Now().UTC()
		room.ClosedAt = &now
		delete(m.roomsByCode, strings.ToUpper(code))
		return room, wasHost, true, nil
	}
	if wasHost {
		room.HostGuestID = nextHost(room)
	}
	return room, wasHost, false, nil
}

func (m *Manager) CloseRoom(code, byGuestID string) (*ActiveRoom, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	room, ok := m.roomsByCode[strings.ToUpper(code)]
	if !ok {
		return nil, ErrRoomNotFound
	}
	if room.HostGuestID != byGuestID {
		return nil, ErrNotHost
	}
	now := time.Now().UTC()
	room.ClosedAt = &now
	delete(m.roomsByCode, strings.ToUpper(code))
	return room, nil
}

func (m *Manager) GetRoom(code string) (*ActiveRoom, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	room, ok := m.roomsByCode[strings.ToUpper(code)]
	if !ok {
		return nil, ErrRoomNotFound
	}
	return room, nil
}

func (m *Manager) RoomPassword(code string) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	room, ok := m.roomsByCode[strings.ToUpper(code)]
	if !ok {
		return "", ErrRoomNotFound
	}
	return room.RoomPassPlain, nil
}

func (m *Manager) MembersSnapshot(code string) ([]Member, string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	room, ok := m.roomsByCode[strings.ToUpper(code)]
	if !ok {
		return nil, "", ErrRoomNotFound
	}
	members := make([]Member, 0, len(room.Members))
	for _, mem := range room.Members {
		members = append(members, *mem)
	}
	sort.Slice(members, func(i, j int) bool { return members[i].JoinOrder < members[j].JoinOrder })
	return members, room.HostGuestID, nil
}

func (m *Manager) NextEventSeq(code string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	room, ok := m.roomsByCode[strings.ToUpper(code)]
	if !ok {
		return 0, ErrRoomNotFound
	}
	seq := room.NextEventSeq
	room.NextEventSeq++
	return seq, nil
}

func nextHost(room *ActiveRoom) string {
	members := make([]*Member, 0, len(room.Members))
	for _, mem := range room.Members {
		members = append(members, mem)
	}
	sort.Slice(members, func(i, j int) bool { return members[i].JoinOrder < members[j].JoinOrder })
	if len(members) == 0 {
		return ""
	}
	return members[0].GuestID
}

func generateCode() string {
	return strings.ToUpper(uuid.NewString()[:6])
}

func sanitizeName(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return "Guest"
	}
	if len([]rune(v)) > 40 {
		r := []rune(v)
		return string(r[:40])
	}
	return v
}
