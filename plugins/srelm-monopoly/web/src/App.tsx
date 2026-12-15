import { ControlWindow } from "./components/ControlWindow";
import { OverlayWindow } from "./components/OverlayWindow";

export default function App() {
  const params = new URLSearchParams(window.location.search);
  const isOverlay =
    params.get("mode") === "overlay" || window.location.hash === "#/overlay";

  return isOverlay ? <OverlayWindow /> : <ControlWindow />;
}
