import { wsUrl } from "./api";

export type WSMessage = {
  type: string;
  room_code?: string;
  guest_id?: string;
  seq?: number;
  payload?: Record<string, unknown>;
};

type Handlers = {
  onMessage: (msg: WSMessage) => void;
  onOpen?: () => void;
  onClose?: () => void;
};

export class ReliableWS {
  private ws: WebSocket | null = null;
  private closed = false;
  private retries = 0;
  private heartbeat: number | null = null;
  private lastSeq = 0;
  private resumeToken = "";

  constructor(private token: string, private handlers: Handlers) {}

  connect() {
    this.closed = false;
    this.open();
  }

  disconnect() {
    this.closed = true;
    if (this.heartbeat) window.clearInterval(this.heartbeat);
    this.ws?.close();
  }

  send(msg: WSMessage) {
    if (this.ws?.readyState === WebSocket.OPEN) {
      this.ws.send(JSON.stringify(msg));
    }
  }

  private open() {
    this.ws = new WebSocket(wsUrl(this.token));
    this.ws.onopen = () => {
      this.retries = 0;
      this.handlers.onOpen?.();
      if (this.lastSeq > 0 && this.resumeToken) {
        this.send({ type: "client.resume", payload: { last_seq: this.lastSeq, resume_token: this.resumeToken } });
      }
      this.send({ type: "client.heartbeat" });
      if (this.heartbeat) window.clearInterval(this.heartbeat);
      this.heartbeat = window.setInterval(() => this.send({ type: "client.heartbeat" }), 20000);
    };
    this.ws.onmessage = (ev) => {
      const parsed = JSON.parse(ev.data) as WSMessage;
      if (parsed.type === "server.welcome" && typeof parsed.payload?.resume_token === "string") {
        this.resumeToken = parsed.payload.resume_token;
      }
      if (parsed.type === "room.resume.accepted" && typeof parsed.payload?.resume_token === "string") {
        this.resumeToken = parsed.payload.resume_token;
      }
      if (typeof parsed.seq === "number" && parsed.seq > this.lastSeq) {
        this.lastSeq = parsed.seq;
      }
      if (parsed.type === "room.resume.rejected") {
        this.lastSeq = 0;
      }
      this.handlers.onMessage(parsed);
    };
    this.ws.onclose = () => {
      this.handlers.onClose?.();
      if (this.heartbeat) window.clearInterval(this.heartbeat);
      if (!this.closed) {
        const delay = Math.min(1000 * 2 ** this.retries, 10000);
        this.retries += 1;
        window.setTimeout(() => this.open(), delay);
      }
    };
  }
}
