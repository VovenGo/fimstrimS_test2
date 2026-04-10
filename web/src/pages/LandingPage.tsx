import { FormEvent, useMemo, useState } from "react";
import { useNavigate } from "react-router-dom";
import { createRoom, joinRoom } from "../lib/api";

const SERVICE_PASSWORD = "7F!mS#2026::Aq9vLx@3tR$uK8nP2zD5hM1wY^cJ4bG";

export function LandingPage() {
  const [tab, setTab] = useState<"create" | "join">("create");
  const [name, setName] = useState("");
  const [roomPassword, setRoomPassword] = useState("");
  const [servicePassword, setServicePassword] = useState("");
  const [code, setCode] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const navigate = useNavigate();

  const submitLabel = useMemo(() => (tab === "create" ? "Создать комнату" : "Войти"), [tab]);

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError("");
    setLoading(true);
    try {
      const data =
        tab === "create"
          ? await createRoom({ name, room_password: roomPassword, service_password: servicePassword })
          : await joinRoom({ name, code, room_password: roomPassword, service_password: servicePassword });

      localStorage.setItem("fimstrims.token", data.token);
      localStorage.setItem("fimstrims.name", data.display_name);
      navigate(`/room/${data.room_code}`);
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setLoading(false);
    }
  };

  return (
    <main className="landing-bg">
      <section className="landing-hero">
        <h1 className="brand-title no-select">fimstrims</h1>
      </section>

      <section className="auth-card">
        <div className="tab-row">
          <button className={tab === "create" ? "tab active" : "tab"} onClick={() => setTab("create")}>Создать комнату</button>
          <button className={tab === "join" ? "tab active" : "tab"} onClick={() => setTab("join")}>Войти в комнату</button>
        </div>

        <form onSubmit={onSubmit} className="auth-form">
          <label>Ваше имя<input value={name} onChange={(e) => setName(e.target.value)} required /></label>
          {tab === "join" && <label>Код комнаты<input value={code} onChange={(e) => setCode(e.target.value.toUpperCase())} required /></label>}
          <label>Пароль комнаты<input value={roomPassword} onChange={(e) => setRoomPassword(e.target.value)} required type="password" /></label>
          <label>Пароль сервиса<input value={servicePassword} onChange={(e) => setServicePassword(e.target.value)} required type="password" /></label>

          <div className="service-pass-hint">
            Пароль сервиса для MVP: <code>{SERVICE_PASSWORD}</code>
          </div>

          {error && <div className="error">{error}</div>}
          <button className="primary" disabled={loading}>{loading ? "..." : submitLabel}</button>
        </form>
      </section>
    </main>
  );
}
