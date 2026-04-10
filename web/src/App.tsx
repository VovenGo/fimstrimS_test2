import { Route, Routes } from "react-router-dom";
import { LandingPage } from "./pages/LandingPage";
import { RoomPage } from "./pages/RoomPage";
import { InvitePage } from "./pages/InvitePage";

export function App() {
  return (
    <Routes>
      <Route path="/" element={<LandingPage />} />
      <Route path="/room/:code" element={<RoomPage />} />
      <Route path="/invite/:code" element={<InvitePage />} />
    </Routes>
  );
}
