import { useState } from "react";
import { api, passkeysSupported, signInWithPasskey, type User } from "./api";
import { ErrorText, Field, Form, useLoad, useTask } from "./ui";

interface Props {
	onDone: (user: User) => void;
}

export function SignIn({ onDone }: Props) {
	const passkey = useTask();
	return (
		<main className="narrow">
			<img className="mark" src="/favicon.svg" alt="" />
			<h1>Pool Scorebug</h1>
			<Form
				submit="Sign in"
				onSubmit={async (data) =>
					onDone(
						await api("POST", "/login", {
							email: data.get("email"),
							password: data.get("password"),
						}),
					)
				}
			>
				<Field
					label="Email"
					name="email"
					type="email"
					autoComplete="username"
					required
				/>
				<Field
					label="Password"
					name="password"
					type="password"
					autoComplete="current-password"
					required
				/>
			</Form>
			{passkeysSupported && (
				<>
					<button
						type="button"
						disabled={passkey.busy}
						onClick={() =>
							passkey.run(async () => onDone(await signInWithPasskey()))
						}
					>
						Sign in with a passkey
					</button>
					<ErrorText>{passkey.error}</ErrorText>
				</>
			)}
			<p className="dim">
				Accounts are by invitation. If you forgot your password, ask your
				administrator for a reset link.
			</p>
		</main>
	);
}

/** Opens a link that makes an account or sets a new password. */
export function Join({ onDone }: Props) {
	const [token] = useState(() => location.hash.slice(1));
	const { data: invite, error } = useLoad(() =>
		api<{ email: string; reset: boolean }>("POST", "/invite/check", { token }),
	);
	if (error)
		return (
			<main className="narrow">
				<h1>This link does not work</h1>
				<ErrorText>{error}</ErrorText>
				<a href="/login">Go to sign in</a>
			</main>
		);
	if (!invite) return null;
	return (
		<main className="narrow">
			<img className="mark" src="/favicon.svg" alt="" />
			<h1>{invite.reset ? "Set a new password" : "Create your account"}</h1>
			<Form
				submit={invite.reset ? "Set password" : "Create account"}
				onSubmit={async (data) => {
					const user = await api<User>("POST", "/invite/accept", {
						token,
						name: data.get("name") ?? "",
						password: data.get("password"),
					});
					// The token is spent, but it need not stay in the history.
					history.replaceState(null, "", "/join");
					onDone(user);
				}}
			>
				<Field
					label="Email"
					value={invite.email}
					autoComplete="username"
					readOnly
				/>
				{!invite.reset && (
					<Field
						label="Your name"
						name="name"
						autoComplete="name"
						maxLength={60}
						required
					/>
				)}
				<Field
					label="New password"
					name="password"
					type="password"
					autoComplete="new-password"
					minLength={12}
					maxLength={128}
					hint="Use at least 12 characters. A few random words are a good choice."
					required
				/>
			</Form>
			{invite.reset && (
				<p className="dim">
					This signs you out on all devices and removes your passkeys. You can
					add them again.
				</p>
			)}
		</main>
	);
}
