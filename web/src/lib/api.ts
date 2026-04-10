const API_BASE = import.meta.env.VITE_API_BASE ?? "http://localhost:8080";

export type RoomAuth = {
  room_code: string;
  guest_id: string;
  display_name: string;
  host_guest_id: string;
  token: string;
};

export async function createRoom(input: { name: string; room_password: string; service_password: string }): Promise<RoomAuth> {
  return request("/api/v1/rooms", { method: "POST", body: JSON.stringify(input) });
}

export async function joinRoom(input: { name: string; code: string; room_password: string; service_password: string }): Promise<RoomAuth> {
  return request("/api/v1/rooms/join", { method: "POST", body: JSON.stringify(input) });
}

export async function roomInvite(code: string) {
  return request(`/api/v1/rooms/${code}/invite`);
}

export async function roomState(code: string, token: string) {
  return request(`/api/v1/rooms/${code}/state`, { headers: { Authorization: `Bearer ${token}` } });
}

export async function roomPassword(code: string, token: string) {
  return request(`/api/v1/rooms/${code}/password`, { headers: { Authorization: `Bearer ${token}` } });
}

export async function leaveRoom(code: string, token: string) {
  return request(`/api/v1/rooms/${code}/leave`, { method: "POST", headers: { Authorization: `Bearer ${token}` } });
}

export async function closeRoom(code: string, token: string) {
  return request(`/api/v1/rooms/${code}/close`, { method: "POST", headers: { Authorization: `Bearer ${token}` } });
}

export async function presign(token: string, file_name: string, content_type: string) {
  return request(`/api/v1/uploads/presign`, {
    method: "POST",
    headers: { Authorization: `Bearer ${token}` },
    body: JSON.stringify({ file_name, content_type })
  });
}

async function request(path: string, init: RequestInit = {}) {
  const headers = {
    "Content-Type": "application/json",
    ...(init.headers ?? {})
  };
  const resp = await fetch(`${API_BASE}${path}`, { ...init, headers });
  if (!resp.ok) {
    const body = await resp.json().catch(() => ({ error: `HTTP ${resp.status}` }));
    throw new Error(body.error || `HTTP ${resp.status}`);
  }
  return resp.json();
}

export function wsUrl(token: string) {
  const base = API_BASE.replace(/^http/, "ws");
  return `${base}/ws?token=${encodeURIComponent(token)}`;
}
