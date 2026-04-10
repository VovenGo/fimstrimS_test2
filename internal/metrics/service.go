package metrics

import (
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

type Service struct {
	roomsCreated       atomic.Int64
	roomsClosed        atomic.Int64
	joinsTotal         atomic.Int64
	leavesTotal        atomic.Int64
	wsConnected        atomic.Int64
	wsDisconnected     atomic.Int64
	wsReconnectResumes atomic.Int64
	wsReplayEvents     atomic.Int64
	wsReplayGaps       atomic.Int64
	sfuOffers          atomic.Int64
	sfuAnswers         atomic.Int64
	sfuIceCandidates   atomic.Int64

	mu    sync.Mutex
	rooms map[string]*roomStats
}

type roomStats struct {
	ConnectedNow int
	Reconnects   int64
	LastSeen     time.Time
}

type TopRoom struct {
	RoomCode     string `json:"room_code"`
	ConnectedNow int    `json:"connected_now"`
	Reconnects   int64  `json:"reconnects"`
}

type Snapshot struct {
	RoomsCreated     int64     `json:"rooms_created"`
	RoomsClosed      int64     `json:"rooms_closed"`
	JoinsTotal       int64     `json:"joins_total"`
	LeavesTotal      int64     `json:"leaves_total"`
	WSConnected      int64     `json:"ws_connected_total"`
	WSDisconnected   int64     `json:"ws_disconnected_total"`
	WSResumeEvents   int64     `json:"ws_resume_events_total"`
	WSReplayEvents   int64     `json:"ws_replay_events_total"`
	WSReplayGaps     int64     `json:"ws_replay_gap_total"`
	SFUOffers        int64     `json:"sfu_offers_total"`
	SFUAnswers       int64     `json:"sfu_answers_total"`
	SFUIceCandidates int64     `json:"sfu_ice_total"`
	TopRooms         []TopRoom `json:"top_rooms"`
}

func New() *Service { return &Service{rooms: map[string]*roomStats{}} }

func (m *Service) IncRoomsCreated()     { m.roomsCreated.Add(1) }
func (m *Service) IncRoomsClosed()      { m.roomsClosed.Add(1) }
func (m *Service) IncJoins()            { m.joinsTotal.Add(1) }
func (m *Service) IncLeaves()           { m.leavesTotal.Add(1) }
func (m *Service) IncWSConnected()      { m.wsConnected.Add(1) }
func (m *Service) IncWSDisconnected()   { m.wsDisconnected.Add(1) }
func (m *Service) IncWSResumeEvents()   { m.wsReconnectResumes.Add(1) }
func (m *Service) IncSFUOffers()        { m.sfuOffers.Add(1) }
func (m *Service) IncSFUAnswers()       { m.sfuAnswers.Add(1) }
func (m *Service) IncSFUIceCandidates() { m.sfuIceCandidates.Add(1) }
func (m *Service) AddWSReplay(events int, gap int64) {
	m.wsReplayEvents.Add(int64(events))
	m.wsReplayGaps.Add(gap)
}

func (m *Service) TrackConnect(roomCode string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rs := m.rooms[roomCode]
	if rs == nil {
		rs = &roomStats{}
		m.rooms[roomCode] = rs
	}
	rs.ConnectedNow++
	rs.LastSeen = time.Now().UTC()
}

func (m *Service) TrackDisconnect(roomCode string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rs := m.rooms[roomCode]
	if rs == nil {
		return
	}
	if rs.ConnectedNow > 0 {
		rs.ConnectedNow--
	}
	rs.LastSeen = time.Now().UTC()
}

func (m *Service) TrackResume(roomCode string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rs := m.rooms[roomCode]
	if rs == nil {
		rs = &roomStats{}
		m.rooms[roomCode] = rs
	}
	rs.Reconnects++
	rs.LastSeen = time.Now().UTC()
}

func (m *Service) Snapshot() Snapshot {
	m.mu.Lock()
	rooms := make([]TopRoom, 0, len(m.rooms))
	for code, rs := range m.rooms {
		rooms = append(rooms, TopRoom{
			RoomCode:     code,
			ConnectedNow: rs.ConnectedNow,
			Reconnects:   rs.Reconnects,
		})
	}
	m.mu.Unlock()
	sort.Slice(rooms, func(i, j int) bool {
		if rooms[i].ConnectedNow == rooms[j].ConnectedNow {
			return rooms[i].Reconnects > rooms[j].Reconnects
		}
		return rooms[i].ConnectedNow > rooms[j].ConnectedNow
	})
	if len(rooms) > 10 {
		rooms = rooms[:10]
	}
	return Snapshot{
		RoomsCreated:     m.roomsCreated.Load(),
		RoomsClosed:      m.roomsClosed.Load(),
		JoinsTotal:       m.joinsTotal.Load(),
		LeavesTotal:      m.leavesTotal.Load(),
		WSConnected:      m.wsConnected.Load(),
		WSDisconnected:   m.wsDisconnected.Load(),
		WSResumeEvents:   m.wsReconnectResumes.Load(),
		WSReplayEvents:   m.wsReplayEvents.Load(),
		WSReplayGaps:     m.wsReplayGaps.Load(),
		SFUOffers:        m.sfuOffers.Load(),
		SFUAnswers:       m.sfuAnswers.Load(),
		SFUIceCandidates: m.sfuIceCandidates.Load(),
		TopRooms:         rooms,
	}
}
