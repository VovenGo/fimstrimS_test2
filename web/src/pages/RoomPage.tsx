import { useEffect, useMemo, useRef, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { Camera, Copy, Mic, MicOff, MonitorUp, Power, RotateCcw, KeyRound } from "lucide-react";
import { closeRoom, leaveRoom, presign, roomPassword as fetchRoomPassword, roomState } from "../lib/api";
import { SFURTC } from "../lib/sfu";
import { ReliableWS } from "../lib/ws";

type Member = {
  guestID: string;
  displayName: string;
  joinOrder: number;
};

type Message = {
  id: string;
  eventID: string;
  guest: string;
  text?: string;
  image?: string;
};

export function RoomPage() {
  const { code = "" } = useParams();
  const roomCode = code.toUpperCase();
  const token = localStorage.getItem("fimstrims.token") || "";
  const navigate = useNavigate();
  const mainVideoRef = useRef<HTMLVideoElement>(null);

  const [members, setMembers] = useState<Member[]>([]);
  const [hostGuestID, setHostGuestID] = useState("");
  const [meGuestID, setMeGuestID] = useState("");
  const [menuOpen, setMenuOpen] = useState(false);
  const [roomPasswordVisible, setRoomPasswordVisible] = useState(false);
  const [chatInput, setChatInput] = useState("");
  const [messages, setMessages] = useState<Message[]>([]);
  const [isMicOn, setMicOn] = useState(false);
  const [deviceId, setDeviceId] = useState("");
  const [audioInputs, setAudioInputs] = useState<MediaDeviceInfo[]>([]);
  const [expanded, setExpanded] = useState(false);
  const [roomPassword, setRoomPassword] = useState("••••••••");
  const [volumes, setVolumes] = useState<Record<string, number>>({});

  const wsRef = useRef<ReliableWS | null>(null);
  const rtcRef = useRef<SFURTC | null>(null);
  const remoteStreams = useRef<Map<string, MediaStream>>(new Map());
  const audioCtxRef = useRef<AudioContext | null>(null);
  const gainRef = useRef<Map<string, GainNode>>(new Map());
  const audioElRef = useRef<Map<string, HTMLAudioElement>>(new Map());
  const messageEventIDs = useRef<Set<string>>(new Set());

  const meIsHost = hostGuestID === meGuestID;

  useEffect(() => {
    if (!token) {
      navigate("/");
      return;
    }

    roomState(roomCode, token)
      .then((state) => {
        setHostGuestID(state.host_guest_id);
        setMeGuestID(state.me_guest_id);
        setMembers((state.members || []).map((m: any) => ({ guestID: m.GuestID || m.guestID, displayName: m.DisplayName || m.displayName, joinOrder: m.JoinOrder || m.join_order || m.joinOrder })));
      })
      .catch(() => navigate("/"));

    const ws = new ReliableWS(token, {
      onOpen: () => {
        ws.send({ type: "client.hello", payload: { room_code: roomCode } });
      },
      onMessage: (msg) => {
        if (msg.type === "room.member.joined" && msg.guest_id) {
          setMembers((prev) => {
            if (prev.some((m) => m.guestID === msg.guest_id)) return prev;
            return [...prev, { guestID: msg.guest_id!, displayName: String(msg.payload?.display_name || "Guest"), joinOrder: Number(msg.payload?.join_order || prev.length + 1) }].sort((a, b) => a.joinOrder - b.joinOrder);
          });
        }
        if (msg.type === "room.host.changed") {
          setHostGuestID(String(msg.payload?.host_guest_id || ""));
        }
        if (msg.type === "room.member.left" && msg.guest_id) {
          setMembers((prev) => prev.filter((m) => m.guestID !== msg.guest_id));
        }
        if (msg.type === "chat.message.created") {
          const eventID = String(msg.payload?.event_id || `${msg.seq || ""}:${msg.guest_id || ""}`);
          if (messageEventIDs.current.has(eventID)) return;
          messageEventIDs.current.add(eventID);
          setMessages((prev) => [...prev, { id: crypto.randomUUID(), eventID, guest: msg.guest_id || "", text: String(msg.payload?.text || ""), image: msg.payload?.image_url as string | undefined }]);
        }
        if (msg.type === "signal.offer" && (msg.guest_id || "") === "sfu") {
          void rtcRef.current?.onOffer(msg.payload?.sdp as RTCSessionDescriptionInit);
        }
        if (msg.type === "signal.answer" && (msg.guest_id || "") === "sfu") {
          void rtcRef.current?.onAnswer(msg.payload?.sdp as RTCSessionDescriptionInit);
        }
        if (msg.type === "signal.ice" && (msg.guest_id || "") === "sfu") {
          void rtcRef.current?.onIce(msg.payload?.candidate as RTCIceCandidateInit);
        }
        if (msg.type === "room.closed" || msg.type === "room.closing") {
          navigate("/");
        }
      }
    });
    ws.connect();
    wsRef.current = ws;

    const rtc = new SFURTC(ws, (guestId, stream) => {
      remoteStreams.current.set(guestId, stream);
      if (!audioCtxRef.current) {
        audioCtxRef.current = new AudioContext();
      }
      if (!audioElRef.current.has(guestId)) {
        const el = new Audio();
        el.autoplay = true;
        el.srcObject = stream;
        void el.play().catch(() => undefined);
        audioElRef.current.set(guestId, el);

        const source = audioCtxRef.current.createMediaStreamSource(stream);
        const gain = audioCtxRef.current.createGain();
        gain.gain.value = (volumes[guestId] ?? 100) / 100;
        source.connect(gain).connect(audioCtxRef.current.destination);
        gainRef.current.set(guestId, gain);
      }
      if (mainVideoRef.current && !mainVideoRef.current.srcObject) {
        mainVideoRef.current.srcObject = stream;
        void mainVideoRef.current.play().catch(() => undefined);
      }
    });
    rtcRef.current = rtc;

    navigator.mediaDevices
      .enumerateDevices()
      .then((devices) => {
        const inputs = devices.filter((d) => d.kind === "audioinput");
        setAudioInputs(inputs);
        if (inputs[0]) setDeviceId(inputs[0].deviceId);
      })
      .catch(() => undefined);

    return () => {
      ws.disconnect();
      rtc.close();
      gainRef.current.forEach((g) => g.disconnect());
      gainRef.current.clear();
      audioElRef.current.forEach((el) => {
        el.pause();
        el.srcObject = null;
      });
      audioElRef.current.clear();
      if (audioCtxRef.current) {
        void audioCtxRef.current.close();
        audioCtxRef.current = null;
      }
      void leaveRoom(roomCode, token).catch(() => undefined);
    };
  }, [navigate, roomCode, token]);

  const inviteLink = `${window.location.origin}/invite/${roomCode}`;

  const toggleMic = async () => {
    if (!rtcRef.current) return;
    if (isMicOn) {
      await rtcRef.current.disableMic();
      setMicOn(false);
      return;
    }
    await rtcRef.current.enableMic(deviceId || undefined);
    setMicOn(true);
  };

  const switchMic = async (newId: string) => {
    setDeviceId(newId);
    if (isMicOn && rtcRef.current) {
      await rtcRef.current.enableMic(newId);
    }
  };

  const sendText = () => {
    if (!chatInput.trim()) return;
    wsRef.current?.send({ type: "chat.message.created", payload: { event_id: crypto.randomUUID(), text: chatInput.trim() } });
    setChatInput("");
  };

  const sendImage = async (file: File) => {
    const p = await presign(token, file.name, file.type);
    await fetch(p.upload_url, { method: "PUT", body: file, headers: { "Content-Type": file.type } });
    wsRef.current?.send({ type: "chat.message.created", payload: { event_id: crypto.randomUUID(), text: "", image_url: p.public_url } });
  };

  const startScreen = async () => {
    const stream = await rtcRef.current?.startScreen(true);
    if (stream && mainVideoRef.current) {
      mainVideoRef.current.srcObject = stream;
      void mainVideoRef.current.play();
    }
    wsRef.current?.send({ type: "media.screen.started", payload: {} });
  };

  const stopScreen = async () => {
    await rtcRef.current?.stopScreen();
    wsRef.current?.send({ type: "media.screen.stopped", payload: {} });
  };

  const restartScreen = async () => {
    const stream = await rtcRef.current?.restartScreen(true);
    if (stream && mainVideoRef.current) {
      mainVideoRef.current.srcObject = stream;
      void mainVideoRef.current.play();
    }
    wsRef.current?.send({ type: "media.screen.started", payload: {} });
  };

  const toggleCam = async () => {
    await rtcRef.current?.enableCam();
    wsRef.current?.send({ type: "media.track.updated", payload: { kind: "video", enabled: true } });
  };

  const close = async () => {
    if (!meIsHost) return;
    await closeRoom(roomCode, token);
    navigate("/");
  };

  const memberLabel = useMemo(() => new Map(members.map((m) => [m.guestID, m.displayName])), [members]);

  return (
    <main className={expanded ? "room-page room-page-expanded" : "room-page"}>
      <section className={expanded ? "stream-panel expanded" : "stream-panel"}>
        <div className="room-code-badge">Код: {roomCode}</div>
        <video ref={mainVideoRef} className="stream-video" autoPlay playsInline />
        <button className="expand-btn" onClick={() => setExpanded((v) => !v)}>
          {expanded ? "Свернуть" : "Развернуть"}
        </button>
      </section>

      <aside className="side-panel">
        <div className="menu-box">
          <button className="menu-toggle" onClick={() => setMenuOpen((v) => !v)}>
            Меню
          </button>
          {menuOpen && (
            <div className="menu-pop">
              <button onClick={() => navigator.clipboard.writeText(inviteLink)}>
                <Copy size={16} /> Скопировать ссылку
              </button>
              <button onClick={startScreen}>
                <MonitorUp size={16} /> Показать экран
              </button>
              <button onClick={stopScreen}>
                <Power size={16} /> Остановить экран
              </button>
              <button onClick={restartScreen}>
                <RotateCcw size={16} /> Перезапустить экран
              </button>
              <button onClick={toggleCam}>
                <Camera size={16} /> Включить веб-камеру
              </button>
              <button
                onMouseEnter={() => {
                  setRoomPasswordVisible(true);
                  if (roomPassword === "••••••••") {
                    void fetchRoomPassword(roomCode, token)
                      .then((d) => setRoomPassword(d.room_password))
                      .catch(() => undefined);
                  }
                }}
                onMouseLeave={() => setRoomPasswordVisible(false)}
                onClick={() => navigator.clipboard.writeText(roomPassword)}
              >
                <KeyRound size={16} /> Пароль комнаты: {roomPasswordVisible ? roomPassword : "••••••"}
              </button>
              {meIsHost && (
                <button className="danger" onClick={close}>
                  Закрыть комнату
                </button>
              )}
            </div>
          )}
        </div>

        <div className="mic-box">
          <button className="icon-btn" onClick={toggleMic}>
            {isMicOn ? <Mic size={18} /> : <MicOff size={18} />}
          </button>
          <select value={deviceId} onChange={(e) => void switchMic(e.target.value)}>
            {audioInputs.map((d) => (
              <option key={d.deviceId} value={d.deviceId}>
                {d.label || "Микрофон"}
              </option>
            ))}
          </select>
        </div>

        <div className="participants-box">
          <h3>Участники</h3>
          <div className="participants-scroll">
            {members.map((m) => (
              <div key={m.guestID} className="participant-row">
                <div className="participant-name">
                  {m.displayName} {m.guestID === hostGuestID ? "(host)" : ""}
                </div>
                <input
                  type="range"
                  min={0}
                  max={200}
                  value={volumes[m.guestID] ?? 100}
                  onChange={(e) => {
                    const v = Number(e.target.value);
                    setVolumes((prev) => ({ ...prev, [m.guestID]: v }));
                    const gain = gainRef.current.get(m.guestID);
                    if (gain) {
                      gain.gain.value = v / 100;
                    }
                  }}
                />
                <span>{volumes[m.guestID] ?? 100}%</span>
              </div>
            ))}
          </div>
        </div>

        <div className="chat-box">
          <h3>Чат</h3>
          <div className="messages">
            {messages.map((m) => (
              <div className="message" key={m.id}>
                <b>{memberLabel.get(m.guest) || "Вы"}:</b> {m.text}
                {m.image && <img src={m.image} alt="attachment" />}
              </div>
            ))}
          </div>
          <div className="chat-controls">
            <input value={chatInput} onChange={(e) => setChatInput(e.target.value)} placeholder="Сообщение" />
            <input
              type="file"
              accept="image/*"
              onChange={(e) => {
                const f = e.target.files?.[0];
                if (f) void sendImage(f);
              }}
            />
            <button onClick={sendText}>Отправить</button>
          </div>
        </div>
      </aside>
    </main>
  );
}
