package media

import (
	"fmt"
	"sync"

	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
)

type SignalOut func(roomCode, guestID, typ string, payload map[string]any)

type SFU struct {
	mu     sync.Mutex
	api    *webrtc.API
	rooms  map[string]*mediaRoom
	signal SignalOut
}

type mediaRoom struct {
	participants map[string]*participant
	tracks       map[string]*trackBinding
}

type participant struct {
	guestID string
	pc      *webrtc.PeerConnection
	senders map[string]*webrtc.RTPSender
}

type trackBinding struct {
	ownerGuestID string
	localTrack   *webrtc.TrackLocalStaticRTP
}

type Stats struct {
	Rooms        int `json:"rooms"`
	Participants int `json:"participants"`
	Tracks       int `json:"tracks"`
}

func NewSFU(signal SignalOut) *SFU {
	m := webrtc.MediaEngine{}
	_ = m.RegisterDefaultCodecs()
	api := webrtc.NewAPI(webrtc.WithMediaEngine(&m))
	return &SFU{api: api, rooms: map[string]*mediaRoom{}, signal: signal}
}

func (s *SFU) HandleOffer(roomCode, guestID string, offer webrtc.SessionDescription) (webrtc.SessionDescription, error) {
	s.mu.Lock()
	p, room, err := s.ensureParticipant(roomCode, guestID)
	if err != nil {
		s.mu.Unlock()
		return webrtc.SessionDescription{}, err
	}
	if err := p.pc.SetRemoteDescription(offer); err != nil {
		s.mu.Unlock()
		return webrtc.SessionDescription{}, err
	}
	for trackID, tr := range room.tracks {
		if tr.ownerGuestID == guestID {
			continue
		}
		if _, ok := p.senders[trackID]; ok {
			continue
		}
		sender, err := p.pc.AddTrack(tr.localTrack)
		if err == nil {
			p.senders[trackID] = sender
		}
	}
	answer, err := p.pc.CreateAnswer(nil)
	if err != nil {
		s.mu.Unlock()
		return webrtc.SessionDescription{}, err
	}
	if err := p.pc.SetLocalDescription(answer); err != nil {
		s.mu.Unlock()
		return webrtc.SessionDescription{}, err
	}
	s.mu.Unlock()
	return answer, nil
}

func (s *SFU) HandleAnswer(roomCode, guestID string, answer webrtc.SessionDescription) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	room := s.rooms[roomCode]
	if room == nil {
		return fmt.Errorf("room not found")
	}
	p := room.participants[guestID]
	if p == nil {
		return fmt.Errorf("participant not found")
	}
	return p.pc.SetRemoteDescription(answer)
}

func (s *SFU) AddICECandidate(roomCode, guestID string, c webrtc.ICECandidateInit) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	room := s.rooms[roomCode]
	if room == nil {
		return fmt.Errorf("room not found")
	}
	p := room.participants[guestID]
	if p == nil {
		return fmt.Errorf("participant not found")
	}
	return p.pc.AddICECandidate(c)
}

func (s *SFU) RemovePeer(roomCode, guestID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	room := s.rooms[roomCode]
	if room == nil {
		return
	}
	p := room.participants[guestID]
	if p != nil {
		_ = p.pc.Close()
		delete(room.participants, guestID)
	}
	for key, tr := range room.tracks {
		if tr.ownerGuestID == guestID {
			delete(room.tracks, key)
			for _, other := range room.participants {
				if sender := other.senders[key]; sender != nil {
					_ = other.pc.RemoveTrack(sender)
					delete(other.senders, key)
					go s.renegotiate(roomCode, other.guestID)
				}
			}
		}
	}
	if len(room.participants) == 0 {
		delete(s.rooms, roomCode)
	}
}

func (s *SFU) ensureParticipant(roomCode, guestID string) (*participant, *mediaRoom, error) {
	room := s.rooms[roomCode]
	if room == nil {
		room = &mediaRoom{participants: map[string]*participant{}, tracks: map[string]*trackBinding{}}
		s.rooms[roomCode] = room
	}
	if p := room.participants[guestID]; p != nil {
		return p, room, nil
	}

	pc, err := s.api.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		return nil, nil, err
	}
	p := &participant{guestID: guestID, pc: pc, senders: map[string]*webrtc.RTPSender{}}
	room.participants[guestID] = p

	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		s.signal(roomCode, guestID, "signal.ice", map[string]any{"candidate": c.ToJSON()})
	})

	pc.OnTrack(func(remote *webrtc.TrackRemote, receiver *webrtc.RTPReceiver) {
		_ = receiver
		trackID := fmt.Sprintf("%s:%s:%s", guestID, remote.Kind().String(), remote.ID())
		localTrack, err := webrtc.NewTrackLocalStaticRTP(remote.Codec().RTPCodecCapability, trackID, "fimstrims")
		if err != nil {
			return
		}

		s.mu.Lock()
		room := s.rooms[roomCode]
		if room == nil {
			s.mu.Unlock()
			return
		}
		room.tracks[trackID] = &trackBinding{ownerGuestID: guestID, localTrack: localTrack}
		for otherGuest, other := range room.participants {
			if otherGuest == guestID {
				continue
			}
			if _, exists := other.senders[trackID]; exists {
				continue
			}
			sender, err := other.pc.AddTrack(localTrack)
			if err == nil {
				other.senders[trackID] = sender
				go s.renegotiate(roomCode, otherGuest)
			}
		}
		s.mu.Unlock()

		buf := make([]byte, 1500)
		for {
			n, _, readErr := remote.Read(buf)
			if readErr != nil {
				return
			}
			packet := &rtp.Packet{}
			if err := packet.Unmarshal(buf[:n]); err != nil {
				continue
			}
			if err := localTrack.WriteRTP(packet); err != nil {
				return
			}
		}
	})

	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		if state == webrtc.PeerConnectionStateFailed || state == webrtc.PeerConnectionStateClosed || state == webrtc.PeerConnectionStateDisconnected {
			s.RemovePeer(roomCode, guestID)
		}
	})
	return p, room, nil
}

func (s *SFU) renegotiate(roomCode, guestID string) {
	s.mu.Lock()
	room := s.rooms[roomCode]
	if room == nil {
		s.mu.Unlock()
		return
	}
	p := room.participants[guestID]
	if p == nil {
		s.mu.Unlock()
		return
	}
	if p.pc.SignalingState() != webrtc.SignalingStateStable {
		s.mu.Unlock()
		return
	}
	offer, err := p.pc.CreateOffer(nil)
	if err != nil {
		s.mu.Unlock()
		return
	}
	if err := p.pc.SetLocalDescription(offer); err != nil {
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	s.signal(roomCode, guestID, "signal.offer", map[string]any{"sdp": offer})
}

func (s *SFU) Stats() Stats {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := Stats{Rooms: len(s.rooms)}
	for _, room := range s.rooms {
		out.Participants += len(room.participants)
		out.Tracks += len(room.tracks)
	}
	return out
}
