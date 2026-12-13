import { type ReactNode, useEffect, useState } from "react";
import { useLive } from "../live";
import { fullFrame, programShows } from "../match";
import { type Layer, layers } from "../types";
import * as L from "./layers";

const components: Record<Layer, (props: L.LayerProps) => ReactNode> = {
	scorebug: L.Scorebug,
	corner: L.Corner,
	scoreboard: L.Scoreboard,
	sidebar: L.Sidebar,
	versus: L.Versus,
	result: L.Result,
	race: L.Race,
	clock: L.ShotClock,
	lowerthird: L.LowerThird,
	ticker: L.Ticker,
	holding: L.Holding,
};

// Full-frame layers go on top of the others.
const order: Layer[] = [
	...layers.filter((l) => !fullFrame.includes(l)),
	...fullFrame,
];

/**
 * One browser source. "program" shows the layers that are switched on in the
 * control page; any other name shows that one layer all the time.
 */
export function Overlay({ path, layer }: { path: string; layer: string }) {
	const { view, offset } = useLive(path);
	if (!view) return null;
	const only = layers.find((l) => l === layer);
	const on = (l: Layer) => (only ? l === only : programShows(view.show, l));

	return (
		<div
			className="stage"
			data-theme={view.theme}
			data-ticker={on("ticker") && !!view.ticker}
		>
			{order.map((l) => {
				const Component = components[l];
				return (
					<Presence key={l} on={on(l)}>
						<Component view={view} offset={offset} />
					</Presence>
				);
			})}
		</div>
	);
}

/** Keeps a layer mounted while its exit animation plays. */
function Presence({ on, children }: { on: boolean; children: ReactNode }) {
	const [mounted, setMounted] = useState(on);
	useEffect(() => {
		if (on) {
			setMounted(true);
			return;
		}
		const timer = setTimeout(() => setMounted(false), 450);
		return () => clearTimeout(timer);
	}, [on]);
	if (!on && !mounted) return null;
	return <div className={on ? "layer" : "layer leaving"}>{children}</div>;
}
