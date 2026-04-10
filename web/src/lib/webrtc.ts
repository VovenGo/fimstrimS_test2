import { ReliableWS } from "./ws";

const TURN_URL = import.meta.env.VITE_TURN_URL ?? "turn:localhost:3478";
const TURN_USER = import.meta.env.VITE_TURN_USER ?? "turnuser";
const TURN_PASS = import.meta.env.VITE_TURN_PASS ?? "turnpass";

type PeerMap = Map<string, RTCPeerConnection>;

export class MeshRTC {
  private peers: PeerMap = new Map();
  private localStream: MediaStream = new MediaStream();
  private screenTrack: MediaStreamTrack | null = null;

  constructor(private ws: ReliableWS, private me: string, private onRemoteTrack: (guestId: string, stream: MediaStream) => void) {}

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
    const cam = this.localStream.getVideoTracks()[0] ?? null;
    await this.replaceTrack("video", cam);
  }

  async ensurePeer(targetGuestId: string, isOfferer: boolean) {
    if (targetGuestId === this.me) return;
    if (this.peers.has(targetGuestId)) return this.peers.get(targetGuestId)!;

    const pc = new RTCPeerConnection({
      iceServers: [{ urls: ["stun:stun.l.google.com:19302"] }, { urls: [TURN_URL], username: TURN_USER, credential: TURN_PASS }]
    });

    this.localStream.getTracks().forEach((track) => pc.addTrack(track, this.localStream));

    pc.onicecandidate = (ev) => {
      if (!ev.candidate) return;
      this.ws.send({ type: "signal.ice", payload: { target_guest_id: targetGuestId, candidate: ev.candidate } });
    };

    const remote = new MediaStream();
    pc.ontrack = (ev) => {
      ev.streams[0].getTracks().forEach((tr) => remote.addTrack(tr));
      this.onRemoteTrack(targetGuestId, remote);
    };

    this.peers.set(targetGuestId, pc);
    if (isOfferer) {
      const offer = await pc.createOffer();
      await pc.setLocalDescription(offer);
      this.ws.send({ type: "signal.offer", payload: { target_guest_id: targetGuestId, sdp: offer } });
    }
    return pc;
  }

  async onOffer(fromGuestId: string, sdp: RTCSessionDescriptionInit) {
    const pc = await this.ensurePeer(fromGuestId, false);
    if (!pc) return;
    await pc.setRemoteDescription(new RTCSessionDescription(sdp));
    const answer = await pc.createAnswer();
    await pc.setLocalDescription(answer);
    this.ws.send({ type: "signal.answer", payload: { target_guest_id: fromGuestId, sdp: answer } });
  }

  async onAnswer(fromGuestId: string, sdp: RTCSessionDescriptionInit) {
    const pc = this.peers.get(fromGuestId);
    if (!pc) return;
    await pc.setRemoteDescription(new RTCSessionDescription(sdp));
  }

  async onIce(fromGuestId: string, candidate: RTCIceCandidateInit) {
    const pc = this.peers.get(fromGuestId);
    if (!pc) return;
    await pc.addIceCandidate(new RTCIceCandidate(candidate));
  }

  close() {
    this.peers.forEach((pc) => pc.close());
    this.peers.clear();
    this.localStream.getTracks().forEach((t) => t.stop());
  }

  private async replaceTrack(kind: "audio" | "video", track: MediaStreamTrack | null) {
    const jobs: Promise<void>[] = [];
    this.peers.forEach((pc) => {
      const sender = pc.getSenders().find((s) => s.track?.kind === kind || (!s.track && kind === "audio"));
      if (sender) {
        jobs.push(sender.replaceTrack(track));
      } else if (track) {
        pc.addTrack(track, this.localStream);
      }
    });
    await Promise.all(jobs);
  }
}
