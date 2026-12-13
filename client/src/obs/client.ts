// A small client for obs-websocket 5, which is part of OBS 28 and later.
// Protocol: https://github.com/obsproject/obs-websocket/blob/master/docs/generated/protocol.md

export type Request = <T = Record<string, unknown>>(
	type: string,
	data?: Record<string, unknown>,
) => Promise<T>;

interface Message {
	op: number;
	d: {
		authentication?: { challenge: string; salt: string };
		requestId?: string;
		requestStatus?: { result: boolean; code: number; comment?: string };
		responseData?: unknown;
	};
}

const TIMEOUT = 10_000;
const WRONG_PASSWORD = 4009;

async function hash(text: string): Promise<string> {
	const bytes = new TextEncoder().encode(text);
	const digest = await crypto.subtle.digest("SHA-256", bytes);
	return btoa(String.fromCharCode(...new Uint8Array(digest)));
}

/** The answer to the challenge, so that the password itself is never sent. */
export const answer = async (
	password: string,
	{ challenge, salt }: { challenge: string; salt: string },
) => hash((await hash(password + salt)) + challenge);

/**
 * Connects to OBS on this computer, runs fn, and disconnects. The address is
 * fixed because a secure page can open an insecure socket only to the computer
 * it is on, and the content security policy allows nothing else.
 */
export async function withObs<T>(
	port: number,
	password: string,
	fn: (request: Request) => Promise<T>,
): Promise<T> {
	const ws = new WebSocket(`ws://127.0.0.1:${port}`);
	const waiting = new Map<string, (d: Message["d"]) => void>();
	let fail: (e: Error) => void = () => {};
	const failed = new Promise<never>((_, reject) => {
		fail = reject;
	});
	// It can fail while nothing waits for it.
	failed.catch(() => {});

	const identified = new Promise<void>((resolve) => {
		ws.onmessage = async (event) => {
			const { op, d }: Message = JSON.parse(event.data);
			if (op === 0) {
				if (d.authentication && !password) {
					fail(new Error("OBS needs its server password"));
					return;
				}
				const authentication =
					d.authentication && (await answer(password, d.authentication));
				ws.send(
					JSON.stringify({
						op: 1,
						d: { rpcVersion: 1, eventSubscriptions: 0, authentication },
					}),
				);
			} else if (op === 2) {
				resolve();
			} else if (op === 7 && d.requestId) {
				waiting.get(d.requestId)?.(d);
				waiting.delete(d.requestId);
			}
		};
	});
	let connected = false;
	ws.onopen = () => {
		connected = true;
	};
	ws.onclose = ({ code }) =>
		fail(
			new Error(
				code === WRONG_PASSWORD
					? "OBS did not accept the password"
					: connected
						? "OBS closed the connection"
						: "Cannot connect to OBS. Do the steps above, and if the browser asks for access to apps on this device, allow it",
			),
		);

	const limit = <R>(work: Promise<R>, ms = TIMEOUT) => {
		const timer = setTimeout(
			() => fail(new Error("OBS did not answer in time")),
			ms,
		);
		return Promise.race([work, failed]).finally(() => clearTimeout(timer));
	};

	let lastId = 0;
	const request: Request = (type, data = {}) =>
		limit(
			new Promise((resolve, reject) => {
				const requestId = String(++lastId);
				waiting.set(requestId, ({ requestStatus, responseData }) =>
					requestStatus?.result
						? resolve((responseData ?? {}) as never)
						: reject(
								new Error(
									`OBS refused ${type}: ${requestStatus?.comment ?? `code ${requestStatus?.code}`}`,
								),
							),
				);
				ws.send(
					JSON.stringify({
						op: 6,
						d: { requestType: type, requestId, requestData: data },
					}),
				);
			}),
		);

	try {
		// Longer, because the browser can ask the person for permission first.
		await limit(identified, 60_000);
		return await fn(request);
	} finally {
		ws.onclose = null;
		ws.close();
	}
}
