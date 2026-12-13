import { useState } from "react";
import {
	addPasskey,
	api,
	type Passkey,
	passkeysSupported,
	type User,
} from "./api";
import {
	Confirm,
	ErrorText,
	Field,
	Form,
	formatDate,
	useLoad,
	useTask,
} from "./ui";

export function Account({ user }: { user: User }) {
	const passkeys = useLoad(() => api<Passkey[]>("GET", "/me/passkeys"));
	const remove = useTask();
	// Changing a key clears the form that has it.
	const [added, setAdded] = useState(0);
	const [changed, setChanged] = useState(0);

	return (
		<>
			<h1>{user.name}</h1>
			<p className="dim">{user.email}</p>
			<div className="columns">
				<section>
					<h2>Passkeys</h2>
					<p>
						A passkey signs you in with your fingerprint, face or device PIN. It
						also works when password sign-in is slowed down by wrong attempts.
					</p>
					<ErrorText>{passkeys.error || remove.error}</ErrorText>
					<ul className="list">
						{passkeys.data?.map((key) => (
							<li key={key.id}>
								<span>
									{key.name}
									<small>Added {formatDate(key.createdAt)}</small>
								</span>
								<Confirm
									label="Remove"
									confirm="Remove passkey"
									onConfirm={() =>
										remove.run(async () => {
											await api("DELETE", `/me/passkeys/${key.id}`);
											await passkeys.reload();
										})
									}
								/>
							</li>
						))}
					</ul>
					{passkeysSupported ? (
						<Form
							key={added}
							submit="Add a passkey"
							onSubmit={async (data) => {
								await addPasskey(
									String(data.get("name")),
									String(data.get("password")),
								);
								await passkeys.reload();
								setAdded((n) => n + 1);
							}}
						>
							<Field
								label="Name"
								name="name"
								placeholder="My phone"
								maxLength={60}
								required
							/>
							<Field
								label="Your password"
								name="password"
								type="password"
								autoComplete="current-password"
								required
							/>
						</Form>
					) : (
						<p className="dim">This browser does not support passkeys.</p>
					)}
				</section>
				<section>
					<h2>Change password</h2>
					<Form
						key={changed}
						submit="Change password"
						onSubmit={async (data) => {
							await api("POST", "/me/password", {
								current: data.get("current"),
								password: data.get("password"),
							});
							setChanged((n) => n + 1);
						}}
					>
						<Field
							label="Current password"
							name="current"
							type="password"
							autoComplete="current-password"
							required
						/>
						<Field
							label="New password"
							name="password"
							type="password"
							autoComplete="new-password"
							minLength={12}
							maxLength={128}
							hint="This signs you out on your other devices."
							required
						/>
					</Form>
					{changed > 0 && <p role="status">Password changed.</p>}
				</section>
			</div>
		</>
	);
}
