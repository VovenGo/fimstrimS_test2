package metrics

import "sync/atomic"

type Service struct {
	roomsCreated       atomic.Int64
	roomsClosed        atomic.Int64
	joinsTotal         atomic.Int64
	leavesTotal        atomic.Int64
	wsConnected        atomic.Int64
	wsDisconnected     atomic.Int64
	wsReconnectResumes atomic.Int64
	sfuOffers          atomic.Int64
	sfuAnswers         atomic.Int64
	sfuIceCandidates   atomic.Int64
}

type Snapshot struct {
	RoomsCreated     int64 `json:"rooms_created"`
	RoomsClosed      int64 `json:"rooms_closed"`
	JoinsTotal       int64 `json:"joins_total"`
	LeavesTotal      int64 `json:"leaves_total"`
	WSConnected      int64 `json:"ws_connected_total"`
	WSDisconnected   int64 `json:"ws_disconnected_total"`
	WSResumeEvents   int64 `json:"ws_resume_events_total"`
	SFUOffers        int64 `json:"sfu_offers_total"`
	SFUAnswers       int64 `json:"sfu_answers_total"`
	SFUIceCandidates int64 `json:"sfu_ice_total"`
}

func New() *Service { return &Service{} }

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

func (m *Service) Snapshot() Snapshot {
	return Snapshot{
		RoomsCreated:     m.roomsCreated.Load(),
		RoomsClosed:      m.roomsClosed.Load(),
		JoinsTotal:       m.joinsTotal.Load(),
		LeavesTotal:      m.leavesTotal.Load(),
		WSConnected:      m.wsConnected.Load(),
		WSDisconnected:   m.wsDisconnected.Load(),
		WSResumeEvents:   m.wsReconnectResumes.Load(),
		SFUOffers:        m.sfuOffers.Load(),
		SFUAnswers:       m.sfuAnswers.Load(),
		SFUIceCandidates: m.sfuIceCandidates.Load(),
	}
}
