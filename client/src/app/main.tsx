import "@fontsource-variable/bricolage-grotesque";
import "@fontsource-variable/jetbrains-mono";
import "./app.css";
import { useCallback, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { Link, Route, Switch, useLocation } from "wouter";
import { Account } from "./Account";
import { type ApiError, api, onSignedOut, type User } from "./api";
import { Boards } from "./Boards";
import { Control } from "./Control";
import { Join, SignIn } from "./SignIn";
import { Users } from "./Users";
import { ErrorText } from "./ui";

function App() {
	// undefined: not known yet. null: signed out.
	const [user, setUser] = useState<User | null>();
	const [error, setError] = useState("");
	const [location, navigate] = useLocation();

	const check = useCallback(() => {
		setError("");
		api<User>("GET", "/me").then(setUser, (e: ApiError) =>
			e.status === 401 ? setUser(null) : setError(e.message),
		);
	}, []);

	useEffect(() => {
		onSignedOut(() => setUser(null));
		check();
	}, [check]);

	const signedIn = (next: User) => {
		setUser(next);
		if (location === "/login" || location === "/join")
			navigate("/", { replace: true });
	};

	// An invite link works even when somebody else is signed in here.
	if (location === "/join") return <Join onDone={signedIn} />;
	if (user === undefined)
		return error ? (
			<main className="narrow">
				<ErrorText>{error}</ErrorText>
				<button type="button" onClick={check}>
					Try again
				</button>
			</main>
		) : null;
	if (!user) return <SignIn onDone={signedIn} />;

	const signOut = () =>
		api("POST", "/logout", {}).then(
			() => setUser(null),
			(e) => setError(e.message),
		);

	return (
		<>
			<header className="top">
				<Link href="/" className="brand">
					<img src="/favicon.svg" alt="" />
					Pool Scorebug
				</Link>
				<nav>
					<Link href="/">Boards</Link>
					{user.admin && <Link href="/users">People</Link>}
					<Link href="/account">Account</Link>
					<button type="button" className="plain" onClick={signOut}>
						Sign out
					</button>
				</nav>
			</header>
			<main>
				<ErrorText>{error}</ErrorText>
				<Switch>
					<Route path="/b/:id">
						{({ id }) => <Control key={id} id={id} />}
					</Route>
					<Route path="/account">
						<Account user={user} />
					</Route>
					<Route path="/users">
						{user.admin ? <Users me={user} /> : <p>Not available.</p>}
					</Route>
					<Route>
						<Boards />
					</Route>
				</Switch>
			</main>
		</>
	);
}

const root = document.getElementById("root");
if (root) createRoot(root).render(<App />);
