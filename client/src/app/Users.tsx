import { useState } from "react";
import { api, type Invite, type User } from "./api";
import {
	Check,
	Confirm,
	ErrorText,
	Field,
	Form,
	formatDate,
	SecretLink,
	useLoad,
	useTask,
} from "./ui";

export function Users({ me }: { me: User }) {
	const { data, error, reload } = useLoad(() =>
		api<{ users: User[]; invites: Invite[] }>("GET", "/admin/users"),
	);
	const task = useTask();
	const [link, setLink] = useState<{ url: string; note: string }>();

	const change = (fn: () => Promise<unknown>) =>
		task.run(async () => {
			await fn();
			await reload();
		});

	const reset = (user: User) =>
		change(async () => {
			const { url } = await api<{ url: string }>(
				"POST",
				`/admin/users/${user.id}/reset`,
				{},
			);
			setLink({
				url,
				note: `Send this password reset link to ${user.name}. It works once, for 24 hours. It is not shown again.`,
			});
		});

	return (
		<>
			<h1>People</h1>
			<ErrorText>{error || task.error}</ErrorText>
			{link && <SecretLink {...link} />}
			<div className="columns">
				<section>
					<h2>Invite a person</h2>
					<Form
						key={data?.invites.length}
						submit="Create invite link"
						onSubmit={async (form) => {
							const email = String(form.get("email"));
							const { url } = await api<{ url: string }>(
								"POST",
								"/admin/invites",
								{ email, admin: form.get("admin") === "on" },
							);
							setLink({
								url,
								note: `Send this link to ${email}. It works once, for 7 days. It is not shown again.`,
							});
							await reload();
						}}
					>
						<Field label="Email" name="email" type="email" required />
						<Check label="Administrator (can invite people)" name="admin" />
					</Form>
					{!!data?.invites.length && (
						<>
							<h3>Links not used yet</h3>
							<ul className="list">
								{data.invites.map((invite) => (
									<li key={invite.id}>
										<span>
											{invite.email}
											<small>
												{invite.reset ? "Password reset" : "Invite"}, expires{" "}
												{formatDate(invite.expiresAt)}
											</small>
										</span>
										<button
											type="button"
											onClick={() =>
												change(() =>
													api("DELETE", `/admin/invites/${invite.id}`),
												)
											}
										>
											Cancel
										</button>
									</li>
								))}
							</ul>
						</>
					)}
				</section>
				<section>
					<h2>Accounts</h2>
					<ul className="list">
						{data?.users.map((user) => (
							<li key={user.id}>
								<span>
									{user.name}
									<small>
										{user.email}
										{user.admin && ", administrator"}
										{user.disabled && ", disabled"}
									</small>
								</span>
								<span className="actions">
									<button type="button" onClick={() => reset(user)}>
										Reset password
									</button>
									{user.id !== me.id &&
										(user.disabled ? (
											<button
												type="button"
												onClick={() =>
													change(() =>
														api("POST", `/admin/users/${user.id}/disabled`, {
															disabled: false,
														}),
													)
												}
											>
												Enable
											</button>
										) : (
											<Confirm
												label="Disable"
												confirm="Disable now"
												onConfirm={() =>
													change(() =>
														api("POST", `/admin/users/${user.id}/disabled`, {
															disabled: true,
														}),
													)
												}
											/>
										))}
								</span>
							</li>
						))}
					</ul>
				</section>
			</div>
		</>
	);
}
