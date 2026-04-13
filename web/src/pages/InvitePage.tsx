import { FormEvent, useEffect, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { joinRoom, roomInvite } from "../lib/api";

export function InvitePage() {
  const { code = "" } = useParams();
  const [name, setName] = useState("");
  const [roomPassword, setRoomPassword] = useState("");
  const [servicePassword, setServicePassword] = useState("");
  const [hostName, setHostName] = useState("");
  const [error, setError] = useState("");
  const navigate = useNavigate();

  useEffect(() => {
    roomInvite(code)
      .then((d) => setHostName(d.host_name))
      .catch((e) => setError((e as Error).message));
  }, [code]);

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError("");
    try {
      const data = await joinRoom({ name, code, room_password: roomPassword, service_password: servicePassword });
      localStorage.setItem("fimstrims.token", data.token);
      localStorage.setItem("fimstrims.name", data.display_name);
      navigate(`/room/${data.room_code}`);
    } catch (err) {
      setError((err as Error).message);
    }
  };

  return (
    <main className="landing-bg">
      <section className="invite-card">
        <h1 className="invite-title no-select">fimstrims</h1>
        <h2>Вход в комнату</h2>
        <p>Код: <b>{code.toUpperCase()}</b> {hostName ? <> · Хост: <b>{hostName}</b></> : null}</p>

        <form className="auth-form" onSubmit={onSubmit}>
          <label>Ваше имя<input value={name} onChange={(e) => setName(e.target.value)} required /></label>
          <label>Пароль комнаты<input value={roomPassword} onChange={(e) => setRoomPassword(e.target.value)} type="password" required /></label>
          <label>Пароль сервиса<input value={servicePassword} onChange={(e) => setServicePassword(e.target.value)} type="password" required /></label>
          {error && <div className="error">{error}</div>}
          <button className="primary">Войти в комнату</button>
        </form>
      </section>
    </main>
  );
}
