import type { View } from "../types";

export interface User {
	id: string;
	email: string;
	name: string;
	admin: boolean;
	disabled: boolean;
}

export interface BoardSummary {
	id: string;
	name: string;
	owned: boolean;
	ownerName: string;
	updatedAt: number;
	view: View;
}

export interface Board extends BoardSummary {
	overlayUrl: string;
	scorers: { id: string; name: string; email: string }[];
}

export interface MatchResult {
	id: number;
	endedAt: number;
	view: View;
}

export interface Invite {
	id: string;
	email: string;
	admin: boolean;
	reset: boolean;
	expiresAt: number;
}

export interface Passkey {
	id: string;
	name: string;
	createdAt: number;
}

export class ApiError extends Error {
	constructor(
		readonly status: number,
		message: string,
	) {
		super(message);
	}
}

let signedOut = () => {};
/** Called when the server says that the session has ended. */
export const onSignedOut = (fn: () => void) => {
	signedOut = fn;
};

export async function api<T = void>(
	method: "GET" | "POST" | "PATCH" | "DELETE",
	path: string,
	body?: unknown,
): Promise<T> {
	let res: Response;
	try {
		res = await fetch(`/api${path}`, {
			method,
			headers: body ? { "Content-Type": "application/json" } : undefined,
			body: body ? JSON.stringify(body) : undefined,
		});
	} catch {
		throw new ApiError(0, "No connection to the server. Try again");
	}
	if (res.status === 204) return undefined as T;
	const data = await res.json().catch(() => ({}));
	if (!res.ok) {
		if (res.status === 401) signedOut();
		throw new ApiError(
			res.status,
			data.error ?? "Something went wrong. Try again",
		);
	}
	return data;
}

// ---- Passkeys ------------------------------------------------------------

export const passkeysSupported =
	typeof PublicKeyCredential !== "undefined" &&
	"parseRequestOptionsFromJSON" in PublicKeyCredential;

interface Ceremony<T> {
	flow: string;
	options: T;
}

async function ceremony(run: () => Promise<Credential | null>) {
	try {
		const credential = await run();
		if (credential) return (credential as PublicKeyCredential).toJSON();
	} catch (e) {
		if (e instanceof DOMException && e.name === "InvalidStateError")
			throw new Error("This device already has a passkey for this account");
	}
	throw new Error("The passkey request was cancelled or timed out");
}

export async function signInWithPasskey(): Promise<User> {
	const { flow, options } = await api<
		Ceremony<PublicKeyCredentialRequestOptionsJSON>
	>("POST", "/passkey/login/begin", {});
	const credential = await ceremony(() =>
		navigator.credentials.get({
			publicKey: PublicKeyCredential.parseRequestOptionsFromJSON(options),
		}),
	);
	return api("POST", `/passkey/login/finish?flow=${flow}`, credential);
}

export async function addPasskey(
	name: string,
	password: string,
): Promise<void> {
	const { flow, options } = await api<
		Ceremony<PublicKeyCredentialCreationOptionsJSON>
	>("POST", "/me/passkeys/begin", { name, password });
	const credential = await ceremony(() =>
		navigator.credentials.create({
			publicKey: PublicKeyCredential.parseCreationOptionsFromJSON(options),
		}),
	);
	return api("POST", `/me/passkeys/finish?flow=${flow}`, credential);
}
