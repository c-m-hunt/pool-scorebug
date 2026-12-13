import { Link, useLocation } from "wouter";
import { playerName } from "../match";
import type { View } from "../types";
import { api, type BoardSummary } from "./api";
import { ErrorText, Field, Form, formatDate, useLoad } from "./ui";

export function matchLine(view: View): string {
	const game = view.games[0];
	const singles = view.format === "singles";
	const home = singles ? playerName(game, "home") : view.home.name;
	const away = singles ? playerName(game, "away") : view.away.name;
	return `${home} ${view.score.home} – ${view.score.away} ${away}`;
}

export function Boards() {
	const [, navigate] = useLocation();
	const { data: boards, error } = useLoad(() =>
		api<BoardSummary[]>("GET", "/boards"),
	);
	return (
		<>
			<h1>Boards</h1>
			<p className="dim">
				A board has one set of overlay links. Set the links up in OBS once, then
				use the same board for each match.
			</p>
			<ErrorText>{error}</ErrorText>
			<div className="boards">
				{boards?.map((board) => (
					<Link key={board.id} href={`/b/${board.id}`} className="board">
						<strong>{board.name}</strong>
						<span>{matchLine(board.view)}</span>
						<small>
							{!board.owned && `Shared by ${board.ownerName}. `}
							Changed {formatDate(board.updatedAt)}
						</small>
					</Link>
				))}
			</div>
			<section className="new-board">
				<h2>New board</h2>
				<Form
					submit="Create board"
					onSubmit={async (data) => {
						const { id } = await api<{ id: string }>("POST", "/boards", {
							name: data.get("name"),
						});
						navigate(`/b/${id}`);
					}}
				>
					<Field
						label="Name"
						name="name"
						placeholder="Table 1"
						maxLength={60}
						required
					/>
				</Form>
			</section>
		</>
	);
}
