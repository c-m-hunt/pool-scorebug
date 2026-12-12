import "@fontsource-variable/bricolage-grotesque";
import "@fontsource-variable/jetbrains-mono";
import "./overlay.css";
import { createRoot } from "react-dom/client";
import { Overlay } from "./Overlay";

// /o/<token>/<layer>?side=left|right
const [, , token, layer] = location.pathname.split("/");
const side = new URLSearchParams(location.search).get("side");
if (side === "left" || side === "right")
	document.documentElement.dataset.side = side;

const root = document.getElementById("root");
if (root)
	createRoot(root).render(
		<Overlay path={`/api/overlay/${token}/live`} layer={layer} />,
	);
