package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/fimstrims/fimstrims/internal/auth"
	"github.com/fimstrims/fimstrims/internal/config"
	"github.com/fimstrims/fimstrims/internal/media"
	"github.com/fimstrims/fimstrims/internal/metrics"
	"github.com/fimstrims/fimstrims/internal/presence"
	"github.com/fimstrims/fimstrims/internal/realtime"
	"github.com/fimstrims/fimstrims/internal/room"
	"github.com/fimstrims/fimstrims/internal/store"
	"github.com/fimstrims/fimstrims/internal/uploads"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/cors"
	"github.com/go-chi/render"
	"github.com/pion/webrtc/v4"
)

type Server struct {
	cfg        config.Config
	store      *store.Store
	rooms      *room.Manager
	verifier   *auth.ServicePasswordVerifier
	hub        *realtime.Hub
	media      *media.SFU
	metrics    *metrics.Service
	presence   *presence.Service
	uploads    *uploads.Service
	discMu     sync.Mutex
	discTimers map[string]*time.Timer
}

func NewServer(cfg config.Config, st *store.Store, rm *room.Manager, ps *presence.Service, up *uploads.Service) *Server {
	s := &Server{cfg: cfg, store: st, rooms: rm, verifier: auth.NewServicePasswordVerifier(cfg.ServicePasswordHash, cfg.ServicePasswordRaw), presence: ps, uploads: up, discTimers: map[string]*time.Timer{}}
	s.metrics = metrics.New()
	s.media = media.NewSFU(func(roomCode, guestID, typ string, payload map[string]any) {
		s.hub.SendTo(roomCode, guestID, realtime.Envelope{
			Type:     typ,
			RoomCode: roomCode,
			GuestID:  "sfu",
			Payload:  payload,
		})
	})
	s.hub = realtime.NewHub(rm, func(roomCode, guestID string) {
		s.metrics.IncWSDisconnected()
		s.metrics.TrackDisconnect(roomCode)
		_, _, err := rm.MarkDisconnected(roomCode, guestID)
		if err != nil {
			return
		}
		key := roomCode + ":" + guestID
		s.discMu.Lock()
		if old := s.discTimers[key]; old != nil {
			old.Stop()
		}
		s.discTimers[key] = time.AfterFunc(time.Duration(cfg.RoomDisconnectGraceS)*time.Second, func() {
			updated, wasHost, isEmpty, err := rm.LeaveNow(roomCode, guestID)
			if err != nil {
				return
			}
			s.media.RemovePeer(roomCode, guestID)
			s.hub.Broadcast(context.Background(), roomCode, realtime.Envelope{
				Type:     "room.member.left",
				RoomCode: roomCode,
				GuestID:  guestID,
			})
			if isEmpty {
				if s.store != nil {
					if err := s.store.CloseRoom(context.Background(), updated.ID); err != nil {
						log.Printf("store close room failed: %v", err)
					}
				}
				s.metrics.IncRoomsClosed()
				s.hub.Broadcast(context.Background(), roomCode, realtime.Envelope{Type: "room.closed", RoomCode: roomCode})
				s.hub.CloseRoom(roomCode)
				return
			}
			s.metrics.IncLeaves()
			if wasHost {
				s.hub.Broadcast(context.Background(), roomCode, realtime.Envelope{
					Type:     "room.host.changed",
					RoomCode: roomCode,
					Payload:  map[string]any{"host_guest_id": updated.HostGuestID},
				})
			}
		})
		s.discMu.Unlock()
	}, func(roomCode, fromGuestID, typ string, payload map[string]any) {
		s.handleSFUSignal(roomCode, fromGuestID, typ, payload)
	}, func(roomCode, guestID string) {
		s.metrics.IncWSConnected()
		s.metrics.TrackConnect(roomCode)
	}, func(roomCode, guestID, resumeToken string, lastSeq int64) (bool, string) {
		if !s.presence.ConsumeResumeToken(context.Background(), roomCode, guestID, resumeToken) {
			return false, ""
		}
		s.metrics.IncWSResumeEvents()
		s.metrics.TrackResume(roomCode)
		newToken, err := s.presence.IssueResumeToken(context.Background(), roomCode, guestID)
		if err != nil {
			log.Printf("issue resume token failed: %v", err)
			return false, ""
		}
		_ = lastSeq
		return true, newToken
	}, func(roomCode, guestID string, replayed int, gap int64) {
		s.metrics.AddWSReplay(replayed, gap)
	}, cfg.AllowedOrigins)
	return s
}

func (s *Server) handleSFUSignal(roomCode, fromGuestID, typ string, payload map[string]any) {
	switch typ {
	case "signal.offer":
		s.metrics.IncSFUOffers()
		rawSDP, ok := payload["sdp"]
		if !ok {
			return
		}
		desc, err := decodeSessionDescription(rawSDP)
		if err != nil {
			return
		}
		answer, err := s.media.HandleOffer(roomCode, fromGuestID, desc)
		if err != nil {
			return
		}
		s.hub.SendTo(roomCode, fromGuestID, realtime.Envelope{
			Type:     "signal.answer",
			RoomCode: roomCode,
			GuestID:  "sfu",
			Payload:  map[string]any{"sdp": answer},
		})
	case "signal.answer":
		s.metrics.IncSFUAnswers()
		rawSDP, ok := payload["sdp"]
		if !ok {
			return
		}
		desc, err := decodeSessionDescription(rawSDP)
		if err != nil {
			return
		}
		_ = s.media.HandleAnswer(roomCode, fromGuestID, desc)
	case "signal.ice":
		s.metrics.IncSFUIceCandidates()
		raw, ok := payload["candidate"]
		if !ok {
			return
		}
		b, err := json.Marshal(raw)
		if err != nil {
			return
		}
		var c webrtc.ICECandidateInit
		if err := json.Unmarshal(b, &c); err != nil {
			return
		}
		_ = s.media.AddICECandidate(roomCode, fromGuestID, c)
	}
}

func decodeSessionDescription(raw any) (webrtc.SessionDescription, error) {
	b, err := json.Marshal(raw)
	if err != nil {
		return webrtc.SessionDescription{}, err
	}
	var d webrtc.SessionDescription
	if err := json.Unmarshal(b, &d); err != nil {
		return webrtc.SessionDescription{}, err
	}
	return d, nil
}

func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(requestLogMiddleware)
	r.Use(cors.Handler(cors.Options{AllowedOrigins: s.cfg.AllowedOrigins, AllowedMethods: []string{"GET", "POST", "OPTIONS"}, AllowedHeaders: []string{"Authorization", "Content-Type"}, AllowCredentials: true}))

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	r.Route("/api/v1", func(api chi.Router) {
		api.Post("/rooms", s.createRoom)
		api.Post("/rooms/join", s.joinRoom)
		api.Post("/rooms/{code}/leave", s.leaveRoom)
		api.Post("/rooms/{code}/close", s.closeRoom)
		api.Get("/rooms/{code}/invite", s.inviteData)
		api.Get("/rooms/{code}/state", s.roomState)
		api.Get("/rooms/{code}/password", s.roomPassword)
		api.Post("/uploads/presign", s.presignUpload)
		api.Get("/ops/metrics", s.opsMetrics)
	})
	r.Get("/ws", s.ws)
	return r
}

type createRoomReq struct {
	Name            string `json:"name"`
	RoomPassword    string `json:"room_password"`
	ServicePassword string `json:"service_password"`
}

type joinRoomReq struct {
	Name            string `json:"name"`
	Code            string `json:"code"`
	RoomPassword    string `json:"room_password"`
	ServicePassword string `json:"service_password"`
}

type roomResp struct {
	RoomCode    string `json:"room_code"`
	GuestID     string `json:"guest_id"`
	DisplayName string `json:"display_name"`
	HostGuestID string `json:"host_guest_id"`
	Token       string `json:"token"`
}

func (s *Server) createRoom(w http.ResponseWriter, r *http.Request) {
	var req createRoomReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]any{"error": "bad request"})
		return
	}
	if !s.verifier.Verify(req.ServicePassword) {
		render.Status(r, http.StatusForbidden)
		render.JSON(w, r, map[string]any{"error": "invalid service password"})
		return
	}
	roomState, member, err := s.rooms.CreateRoom(req.Name, req.RoomPassword)
	if err != nil {
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]any{"error": err.Error()})
		return
	}
	if s.store != nil {
		if err := s.store.CreateRoom(r.Context(), store.RoomRecord{ID: roomState.ID, Code: roomState.Code, HostGuestID: roomState.HostGuestID, RoomPasswordH: roomState.RoomPassHash, CreatedAt: roomState.CreatedAt, LastActivityAt: roomState.CreatedAt}); err != nil {
			log.Printf("store create room failed: %v", err)
		}
		if err := s.store.AddMember(r.Context(), store.MemberRecord{ID: member.MemberID, RoomID: roomState.ID, GuestID: member.GuestID, DisplayName: member.DisplayName, JoinedAt: time.Now().UTC(), JoinOrder: member.JoinOrder}); err != nil {
			log.Printf("store add member failed: %v", err)
		}
	}
	s.metrics.IncRoomsCreated()
	s.metrics.IncJoins()
	token, _ := auth.SignSession(s.cfg.JWTSecret, roomState.Code, member.GuestID, member.DisplayName)
	render.Status(r, http.StatusCreated)
	render.JSON(w, r, roomResp{RoomCode: roomState.Code, GuestID: member.GuestID, DisplayName: member.DisplayName, HostGuestID: roomState.HostGuestID, Token: token})
}

func (s *Server) joinRoom(w http.ResponseWriter, r *http.Request) {
	var req joinRoomReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]any{"error": "bad request"})
		return
	}
	if !s.verifier.Verify(req.ServicePassword) {
		render.Status(r, http.StatusForbidden)
		render.JSON(w, r, map[string]any{"error": "invalid service password"})
		return
	}
	roomState, member, err := s.rooms.JoinRoom(req.Code, req.Name, req.RoomPassword)
	if err != nil {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]any{"error": err.Error()})
		return
	}
	if s.store != nil {
		if err := s.store.AddMember(r.Context(), store.MemberRecord{ID: member.MemberID, RoomID: roomState.ID, GuestID: member.GuestID, DisplayName: member.DisplayName, JoinedAt: time.Now().UTC(), JoinOrder: member.JoinOrder}); err != nil {
			log.Printf("store add member failed: %v", err)
		}
	}
	s.metrics.IncJoins()
	token, _ := auth.SignSession(s.cfg.JWTSecret, roomState.Code, member.GuestID, member.DisplayName)
	s.hub.Broadcast(r.Context(), roomState.Code, realtime.Envelope{Type: "room.member.joined", RoomCode: roomState.Code, GuestID: member.GuestID, Payload: map[string]any{"display_name": member.DisplayName, "join_order": member.JoinOrder}})
	render.JSON(w, r, roomResp{RoomCode: roomState.Code, GuestID: member.GuestID, DisplayName: member.DisplayName, HostGuestID: roomState.HostGuestID, Token: token})
}

func (s *Server) leaveRoom(w http.ResponseWriter, r *http.Request) {
	claims, ok := s.authFromReq(r)
	if !ok {
		render.Status(r, http.StatusUnauthorized)
		render.JSON(w, r, map[string]any{"error": "unauthorized"})
		return
	}
	code := strings.ToUpper(chi.URLParam(r, "code"))
	if claims.RoomCode != code {
		render.Status(r, http.StatusForbidden)
		render.JSON(w, r, map[string]any{"error": "invalid room"})
		return
	}
	roomState, wasHost, isEmpty, err := s.rooms.LeaveNow(code, claims.GuestID)
	if err != nil {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]any{"error": err.Error()})
		return
	}
	if isEmpty {
		if s.store != nil {
			if err := s.store.CloseRoom(r.Context(), roomState.ID); err != nil {
				log.Printf("store close room failed: %v", err)
			}
		}
		s.metrics.IncRoomsClosed()
		s.media.RemovePeer(code, claims.GuestID)
		s.hub.Broadcast(r.Context(), code, realtime.Envelope{Type: "room.closed", RoomCode: code})
		s.hub.CloseRoom(code)
		render.JSON(w, r, map[string]any{"closed": true})
		return
	}
	s.metrics.IncLeaves()
	s.hub.Broadcast(r.Context(), code, realtime.Envelope{Type: "room.member.left", RoomCode: code, GuestID: claims.GuestID})
	s.media.RemovePeer(code, claims.GuestID)
	if wasHost {
		s.hub.Broadcast(r.Context(), code, realtime.Envelope{Type: "room.host.changed", RoomCode: code, Payload: map[string]any{"host_guest_id": roomState.HostGuestID}})
	}
	if s.store != nil {
		if err := s.store.TouchRoom(r.Context(), roomState.ID); err != nil {
			log.Printf("store touch room failed: %v", err)
		}
	}
	render.JSON(w, r, map[string]any{"ok": true})
}

func (s *Server) closeRoom(w http.ResponseWriter, r *http.Request) {
	claims, ok := s.authFromReq(r)
	if !ok {
		render.Status(r, http.StatusUnauthorized)
		render.JSON(w, r, map[string]any{"error": "unauthorized"})
		return
	}
	code := strings.ToUpper(chi.URLParam(r, "code"))
	if claims.RoomCode != code {
		render.Status(r, http.StatusForbidden)
		render.JSON(w, r, map[string]any{"error": "forbidden"})
		return
	}
	roomState, err := s.rooms.CloseRoom(code, claims.GuestID)
	if err != nil {
		render.Status(r, http.StatusForbidden)
		render.JSON(w, r, map[string]any{"error": err.Error()})
		return
	}
	if s.store != nil {
		if err := s.store.CloseRoom(r.Context(), roomState.ID); err != nil {
			log.Printf("store close room failed: %v", err)
		}
	}
	s.metrics.IncRoomsClosed()
	for _, m := range roomState.Members {
		s.media.RemovePeer(code, m.GuestID)
	}
	s.hub.Broadcast(r.Context(), code, realtime.Envelope{Type: "room.closing", RoomCode: code})
	s.hub.CloseRoom(code)
	render.JSON(w, r, map[string]any{"ok": true})
}

func (s *Server) opsMetrics(w http.ResponseWriter, r *http.Request) {
	render.JSON(w, r, map[string]any{
		"counters": s.metrics.Snapshot(),
		"sfu":      s.media.Stats(),
		"ts":       time.Now().UTC(),
	})
}

func (s *Server) inviteData(w http.ResponseWriter, r *http.Request) {
	code := strings.ToUpper(chi.URLParam(r, "code"))
	members, hostID, err := s.rooms.MembersSnapshot(code)
	if err != nil {
		render.Status(r, http.StatusNotFound)
		render.JSON(w, r, map[string]any{"error": "room not found"})
		return
	}
	hostName := ""
	for _, m := range members {
		if m.GuestID == hostID {
			hostName = m.DisplayName
			break
		}
	}
	render.JSON(w, r, map[string]any{"room_code": code, "host_name": hostName, "require_room_password": true})
}

func (s *Server) roomState(w http.ResponseWriter, r *http.Request) {
	claims, ok := s.authFromReq(r)
	if !ok {
		render.Status(r, http.StatusUnauthorized)
		render.JSON(w, r, map[string]any{"error": "unauthorized"})
		return
	}
	code := strings.ToUpper(chi.URLParam(r, "code"))
	if claims.RoomCode != code {
		render.Status(r, http.StatusForbidden)
		render.JSON(w, r, map[string]any{"error": "forbidden"})
		return
	}
	members, hostID, err := s.rooms.MembersSnapshot(code)
	if err != nil {
		render.Status(r, http.StatusNotFound)
		render.JSON(w, r, map[string]any{"error": "room not found"})
		return
	}
	render.JSON(w, r, map[string]any{"room_code": code, "host_guest_id": hostID, "members": members, "me_guest_id": claims.GuestID})
}

func (s *Server) roomPassword(w http.ResponseWriter, r *http.Request) {
	claims, ok := s.authFromReq(r)
	if !ok {
		render.Status(r, http.StatusUnauthorized)
		render.JSON(w, r, map[string]any{"error": "unauthorized"})
		return
	}
	code := strings.ToUpper(chi.URLParam(r, "code"))
	if claims.RoomCode != code {
		render.Status(r, http.StatusForbidden)
		render.JSON(w, r, map[string]any{"error": "forbidden"})
		return
	}
	pass, err := s.rooms.RoomPassword(code)
	if err != nil {
		render.Status(r, http.StatusNotFound)
		render.JSON(w, r, map[string]any{"error": "room not found"})
		return
	}
	render.JSON(w, r, map[string]any{"room_password": pass})
}

func (s *Server) presignUpload(w http.ResponseWriter, r *http.Request) {
	claims, ok := s.authFromReq(r)
	if !ok {
		render.Status(r, http.StatusUnauthorized)
		render.JSON(w, r, map[string]any{"error": "unauthorized"})
		return
	}
	var req struct {
		FileName    string `json:"file_name"`
		ContentType string `json:"content_type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]any{"error": "bad request"})
		return
	}
	putURL, publicURL, err := s.uploads.PresignPut(r.Context(), claims.RoomCode, req.FileName, req.ContentType)
	if err != nil {
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]any{"error": err.Error()})
		return
	}
	render.JSON(w, r, map[string]any{"upload_url": putURL, "public_url": publicURL})
}

func (s *Server) ws(w http.ResponseWriter, r *http.Request) {
	claims, ok := s.authFromReq(r)
	if !ok {
		if qt := r.URL.Query().Get("token"); qt != "" {
			if parsed, err := auth.ParseSession(s.cfg.JWTSecret, qt); err == nil {
				claims = parsed
				ok = true
			}
		}
	}
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	rm, err := s.rooms.GetRoom(claims.RoomCode)
	if err != nil || rm == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	_, _, err = s.rooms.Reconnect(claims.RoomCode, claims.GuestID)
	if err != nil {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	key := claims.RoomCode + ":" + claims.GuestID
	s.discMu.Lock()
	if t := s.discTimers[key]; t != nil {
		t.Stop()
		delete(s.discTimers, key)
	}
	s.discMu.Unlock()
	resume, err := s.presence.IssueResumeToken(context.Background(), claims.RoomCode, claims.GuestID)
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	if s.store != nil {
		if err := s.store.AddRoomEvent(r.Context(), rm.ID, "ws_connected", map[string]any{"guest_id": claims.GuestID}); err != nil {
			log.Printf("store add room event failed: %v", err)
		}
	}
	if err := s.hub.ServeWS(w, r, claims.RoomCode, claims.GuestID, map[string]any{"resume_token": resume}); err != nil {
		return
	}
}

func (s *Server) authFromReq(r *http.Request) (auth.SessionClaims, bool) {
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
		return auth.SessionClaims{}, false
	}
	tok := strings.TrimPrefix(authHeader, "Bearer ")
	claims, err := auth.ParseSession(s.cfg.JWTSecret, tok)
	if err != nil {
		return auth.SessionClaims{}, false
	}
	return claims, true
}

func IsNotFound(err error) bool {
	return errors.Is(err, sql.ErrNoRows)
}
