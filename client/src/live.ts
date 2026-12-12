import { useCallback, useEffect, useState } from "react";
import type { StateMessage, View } from "./types";

export type LiveStatus = "connecting" | "live" | "offline" | "gone";

export interface Live {
	view: View | null;
	status: LiveStatus;
	/** Server time minus local time, so that countdowns agree everywhere. */
	offset: number;
	/** Use a state that arrived some other way, such as in a reply. */
	accept: (message: StateMessage) => void;
}

// The server sends a heartbeat each 25 seconds.
const silenceLimit = 60_000;
const goneCode = 4404;

/**
 * Follows a board over a WebSocket and reconnects for as long as it is mounted.
 * While it is offline the last known state stays, because a score that is a few
 * seconds old is better on a stream than a gap.
 */
export function useLive(path: string): Live {
	const [message, setMessage] = useState<StateMessage | null>(null);
	const [offset, setOffset] = useState(0);
	const [status, setStatus] = useState<LiveStatus>("connecting");

	const accept = useCallback((next: StateMessage) => {
		setOffset(next.now - Date.now());
		setMessage((old) => (old && old.rev > next.rev ? old : next));
	}, []);

	useEffect(() => {
		let socket: WebSocket | undefined;
		let retry: number | undefined;
		let watchdog: number | undefined;
		let failures = 0;
		let stopped = false;

		const connect = () => {
			const url = new URL(path, location.href);
			url.protocol = url.protocol.replace("http", "ws");
			const ws = new WebSocket(url);
			socket = ws;
			let ended = false;

			const end = (code: number) => {
				if (ended || stopped) return;
				ended = true;
				clearTimeout(watchdog);
				if (code === goneCode) {
					setMessage(null);
					setStatus("gone");
					retry = window.setTimeout(connect, 60_000);
					return;
				}
				setStatus("offline");
				// Random, so that all overlays do not return at the same moment
				// after the server restarts.
				const delay = Math.min(500 * 2 ** failures, 10_000);
				failures += 1;
				retry = window.setTimeout(connect, delay * (0.5 + Math.random()));
			};

			const heard = () => {
				clearTimeout(watchdog);
				watchdog = window.setTimeout(() => {
					end(0);
					ws.close();
				}, silenceLimit);
			};

			heard();
			ws.onclose = (event) => end(event.code);
			ws.onmessage = (event) => {
				if (ended || stopped) return;
				heard();
				const data = JSON.parse(event.data);
				if (data.heartbeat) return;
				failures = 0;
				setStatus("live");
				accept(data);
			};
		};

		connect();
		return () => {
			stopped = true;
			clearTimeout(retry);
			clearTimeout(watchdog);
			socket?.close();
		};
	}, [path, accept]);

	return { view: message?.view ?? null, status, offset, accept };
}
