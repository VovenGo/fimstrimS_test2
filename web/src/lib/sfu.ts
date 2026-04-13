import { ReliableWS } from "./ws";

export class SFURTC {
  private pc: RTCPeerConnection;
  private localStream: MediaStream = new MediaStream();
  private screenTrack: MediaStreamTrack | null = null;

  constructor(private ws: ReliableWS, private onRemoteTrack: (ownerGuestID: string, stream: MediaStream) => void) {
    this.pc = new RTCPeerConnection({
      iceServers: [
        { urls: ["stun:stun.l.google.com:19302"] },
        {
          urls: [import.meta.env.VITE_TURN_URL ?? "turn:localhost:3478"],
          username: import.meta.env.VITE_TURN_USER ?? "turnuser",
          credential: import.meta.env.VITE_TURN_PASS ?? "turnpass"
        }
      ]
    });

    this.pc.onicecandidate = (ev) => {
      if (!ev.candidate) return;
      this.ws.send({ type: "signal.ice", payload: { target_guest_id: "sfu", candidate: ev.candidate.toJSON() } });
    };

    this.pc.onnegotiationneeded = async () => {
      await this.sendOffer();
    };

    this.pc.ontrack = (ev) => {
      const stream = ev.streams[0] ?? new MediaStream([ev.track]);
      const owner = (ev.track.id.split(":")[0] || "unknown").trim();
      this.onRemoteTrack(owner, stream);
    };
  }

  getLocalStream() {
    return this.localStream;
  }

  async enableMic(deviceId?: string) {
    const stream = await navigator.mediaDevices.getUserMedia({
      audio: {
        deviceId: deviceId ? { exact: deviceId } : undefined,
        echoCancellation: true,
        noiseSuppression: true,
        autoGainControl: true
      },
      video: false
    });
    const track = stream.getAudioTracks()[0];
    const prev = this.localStream.getAudioTracks()[0];
    if (prev) {
      this.localStream.removeTrack(prev);
      prev.stop();
    }
    this.localStream.addTrack(track);
    await this.replaceTrack("audio", track);
    return track;
  }

  async disableMic() {
    const t = this.localStream.getAudioTracks()[0];
    if (!t) return;
    this.localStream.removeTrack(t);
    t.stop();
    await this.replaceTrack("audio", null);
  }

  async enableCam() {
    const stream = await navigator.mediaDevices.getUserMedia({ video: true, audio: false });
    const track = stream.getVideoTracks()[0];
    const prev = this.localStream.getVideoTracks()[0];
    if (prev && prev !== this.screenTrack) {
      this.localStream.removeTrack(prev);
      prev.stop();
    }
    this.localStream.addTrack(track);
    await this.replaceTrack("video", track);
  }

  async startScreen(withAudio: boolean) {
    const stream = await navigator.mediaDevices.getDisplayMedia({ video: true, audio: withAudio });
    const track = stream.getVideoTracks()[0];
    this.screenTrack = track;
    track.onended = () => {
      void this.stopScreen();
    };
    await this.replaceTrack("video", track);
    return stream;
  }

  async stopScreen() {
    if (this.screenTrack) {
      this.screenTrack.stop();
      this.screenTrack = null;
    }
    const cam = this.localStream.getVideoTracks().find((t) => t.readyState === "live") ?? null;
    await this.replaceTrack("video", cam);
  }

  async restartScreen(withAudio: boolean) {
    await this.stopScreen();
    return this.startScreen(withAudio);
  }

  async onOffer(sdp: RTCSessionDescriptionInit) {
    await this.pc.setRemoteDescription(new RTCSessionDescription(sdp));
    const answer = await this.pc.createAnswer();
    await this.pc.setLocalDescription(answer);
    this.ws.send({ type: "signal.answer", payload: { target_guest_id: "sfu", sdp: answer } });
  }

  async onAnswer(sdp: RTCSessionDescriptionInit) {
    if (this.pc.signalingState === "stable") return;
    await this.pc.setRemoteDescription(new RTCSessionDescription(sdp));
  }

  async onIce(candidate: RTCIceCandidateInit) {
    try {
      await this.pc.addIceCandidate(new RTCIceCandidate(candidate));
    } catch {
      // Candidate can arrive before remote description during reconnect races.
    }
  }

  close() {
    this.localStream.getTracks().forEach((t) => t.stop());
    this.pc.close();
  }

  private async sendOffer() {
    if (this.pc.signalingState !== "stable") return;
    const offer = await this.pc.createOffer();
    await this.pc.setLocalDescription(offer);
    this.ws.send({ type: "signal.offer", payload: { target_guest_id: "sfu", sdp: offer } });
  }

  private async replaceTrack(kind: "audio" | "video", track: MediaStreamTrack | null) {
    const sender = this.pc.getSenders().find((s) => s.track?.kind === kind);
    if (sender) {
      await sender.replaceTrack(track);
      return;
    }
    if (track) {
      this.pc.addTrack(track, this.localStream);
    }
  }
}
