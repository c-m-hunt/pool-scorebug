import { useState } from "react";
import { useLocation } from "wouter";
import { type LiveStatus, useLive } from "../live";
import { liveGame, nextGame, playerName } from "../match";
import type { Game, Op, Side, StateMessage, View } from "../types";
import { api, type Board } from "./api";
import { OverlaysTab } from "./OverlaysTab";
import { SetupTab } from "./SetupTab";
import {
	Choice,
	Confirm,
	ErrorText,
	Field,
	Form,
	useLoad,
	useTask,
} from "./ui";

export interface TabProps {
	view: View;
	send: (op: Op) => Promise<boolean>;
}

const statusText: Record<LiveStatus, string> = {
	connecting: "Connecting",
	live: "Live",
	offline: "Reconnecting",
	gone: "No access",
};

const tabs = ["Score", "Overlays", "Match", "Board"] as const;

export function Control({ id }: { id: string }) {
	const {
		data: board,
		error,
		reload,
	} = useLoad(() => api<Board>("GET", `/boards/${id}`));
	const { view, status, accept } = useLive(`/api/boards/${id}/live`);
	const [tab, setTab] = useState<(typeof tabs)[number]>("Score");
	const task = useTask();

	if (error) return <ErrorText>{error}</ErrorText>;
	if (!board) return null;
	if (status === "gone")
		return <ErrorText>This board was deleted, or you lost access.</ErrorText>;
	if (!view) return <p className="dim">{statusText[status]}…</p>;

	const send = (op: Op) =>
		task.run(async () =>
			accept(await api<StateMessage>("POST", `/boards/${id}/ops`, op)),
		);

	return (
		<div className="control">
			<div className="control-head">
				<h1>{board.name}</h1>
				<span className="status" data-status={status} role="status">
					{statusText[status]}
				</span>
			</div>
			<div className="tabs" role="tablist">
				{tabs.map((name) => (
					<button
						key={name}
						type="button"
						role="tab"
						aria-selected={tab === name}
						onClick={() => setTab(name)}
					>
						{name}
					</button>
				))}
			</div>
			<ErrorText>{task.error}</ErrorText>
			{tab === "Score" && <ScoreTab view={view} send={send} />}
			{tab === "Overlays" && (
				<OverlaysTab
					view={view}
					send={send}
					board={board}
					onLinkReplaced={reload}
				/>
			)}
			{tab === "Match" && <SetupTab view={view} send={send} boardId={id} />}
			{tab === "Board" && <BoardTab board={board} reload={reload} />}
		</div>
	);
}

// ---- Score ---------------------------------------------------------------

const sides: Side[] = ["home", "away"];

function ScoreTab({ view, send }: TabProps) {
	const game = liveGame(view);
	const next = nextGame(view);
	const singles = view.format === "singles";
	return (
		<>
			{game ? (
				<LiveGame game={game} view={view} send={send} />
			) : (
				<p>No game is live. Choose one from the list.</p>
			)}
			{!singles && next && (!game || game.winner) && (
				<button
					type="button"
					className="primary wide"
					onClick={() => send({ type: "live", gameId: next.id })}
				>
					Next game: {playerName(next, "home")} v {playerName(next, "away")}
				</button>
			)}

			{!singles && (
				<section>
					<div className="team-score">
						<h2>Team score</h2>
						{sides.map((side) => (
							<div key={side}>
								<span>{view[side].name}</span>
								{!view.autoScore && (
									<button
										type="button"
										aria-label={`Take one from ${view[side].name}`}
										onClick={() => send({ type: "teamScore", side, delta: -1 })}
									>
										−
									</button>
								)}
								<b>{view.score[side]}</b>
								{!view.autoScore && (
									<button
										type="button"
										aria-label={`Add one to ${view[side].name}`}
										onClick={() => send({ type: "teamScore", side, delta: 1 })}
									>
										+
									</button>
								)}
							</div>
						))}
					</div>
					<ul className="list">
						{view.games.map((g) => (
							<li key={g.id} data-live={g.live}>
								<span>
									{playerName(g, "home")}{" "}
									<b>
										{g.score.home}–{g.score.away}
									</b>{" "}
									{playerName(g, "away")}
									{g.winner && <small>{playerName(g, g.winner)} won</small>}
								</span>
								{g.live ? (
									<span className="live-tag">Live</span>
								) : (
									<button
										type="button"
										onClick={() => send({ type: "live", gameId: g.id })}
									>
										Make live
									</button>
								)}
							</li>
						))}
					</ul>
				</section>
			)}
			<ClockControl view={view} send={send} />
		</>
	);
}

function LiveGame({ game, view, send }: TabProps & { game: Game }) {
	const update = (fields: Partial<Game>) =>
		send({
			type: "updateGame",
			gameId: game.id,
			game: {
				home: game.home,
				away: game.away,
				breaker: game.breaker,
				homeBalls: game.homeBalls,
				...fields,
			},
		});
	return (
		<section className="live-game">
			<div className="scorers">
				{sides.map((side) => {
					const name = playerName(game, side);
					return (
						<div key={side} className="scorer">
							<strong>{name}</strong>
							<small>
								{game.winner === side
									? "Winner"
									: !game.winner && game.breaking === side
										? "To break"
										: " "}
							</small>
							<output>{game.score[side]}</output>
							<button
								type="button"
								className="primary big"
								aria-label={`Frame to ${name}`}
								disabled={!!game.winner}
								onClick={() =>
									send({ type: "frame", gameId: game.id, side, delta: 1 })
								}
							>
								+1 frame
							</button>
							<button
								type="button"
								aria-label={`Take a frame from ${name}`}
								disabled={!game.score[side]}
								onClick={() =>
									send({ type: "frame", gameId: game.id, side, delta: -1 })
								}
							>
								Undo
							</button>
						</div>
					);
				})}
			</div>
			<div className="choices">
				<Choice
					label={`${playerName(game, "home")} is on`}
					value={game.homeBalls}
					options={[
						["red", "Red"],
						["yellow", "Yellow"],
						["", "Open"],
					]}
					onChange={(homeBalls) => update({ homeBalls })}
				/>
				<Choice
					label="First break"
					value={game.breaker}
					options={[
						["home", "Home"],
						["away", "Away"],
						["", "Not shown"],
					]}
					onChange={(breaker) => update({ breaker })}
				/>
			</div>
			<p className="dim">Race to {view.raceTo}</p>
		</section>
	);
}

function ClockControl({ view, send }: TabProps) {
	const { clock } = view;
	return (
		<section>
			<h2>Shot clock</h2>
			<div className="actions">
				<button
					type="button"
					className="primary"
					onClick={() => send({ type: "clock", action: "restart" })}
				>
					{clock.running ? "Restart" : "Start"} {clock.seconds}s
				</button>
				{clock.running ? (
					<button
						type="button"
						onClick={() => send({ type: "clock", action: "stop" })}
					>
						Pause
					</button>
				) : (
					<button
						type="button"
						disabled={clock.remainingMs === clock.seconds * 1000}
						onClick={() => send({ type: "clock", action: "start" })}
					>
						Continue
					</button>
				)}
				<button
					type="button"
					onClick={() => send({ type: "clock", action: "extend" })}
				>
					Extension
				</button>
				<button
					type="button"
					aria-pressed={!!view.show.clock}
					onClick={() =>
						send({ type: "show", layer: "clock", on: !view.show.clock })
					}
				>
					{view.show.clock ? "Hide on stream" : "Show on stream"}
				</button>
			</div>
			<Choice
				label="Time for each shot"
				value={String(clock.seconds)}
				options={["20", "30", "45", "60"].map((s) => [s, `${s}s`])}
				onChange={(s) =>
					send({ type: "clock", action: "reset", seconds: Number(s) })
				}
			/>
		</section>
	);
}

// ---- Board ---------------------------------------------------------------

function BoardTab({ board, reload }: { board: Board; reload: () => unknown }) {
	const task = useTask();
	const [, navigate] = useLocation();
	const path = `/boards/${board.id}`;
	if (!board.owned)
		return (
			<p>
				{board.ownerName} owns this board and shares it with you. You can score
				matches and control the overlays.
			</p>
		);
	return (
		<div className="columns">
			<section>
				<h2>Scorers</h2>
				<p>A scorer can change the score, the match and the overlays.</p>
				<ErrorText>{task.error}</ErrorText>
				<ul className="list">
					{board.scorers.map((scorer) => (
						<li key={scorer.id}>
							<span>
								{scorer.name}
								<small>{scorer.email}</small>
							</span>
							<Confirm
								label="Remove"
								confirm="Remove scorer"
								onConfirm={() =>
									task.run(async () => {
										await api("DELETE", `${path}/scorers/${scorer.id}`);
										await reload();
									})
								}
							/>
						</li>
					))}
				</ul>
				{board.scorers.length > 0 && (
					<p className="dim">
						A person that you remove may still have the overlay links. Replace
						the links if that matters.
					</p>
				)}
				<Form
					key={board.scorers.length}
					submit="Add scorer"
					onSubmit={async (data) => {
						await api("POST", `${path}/scorers`, { email: data.get("email") });
						await reload();
					}}
				>
					<Field label="Email" name="email" type="email" required />
				</Form>
			</section>
			<section>
				<h2>Name</h2>
				<Form
					submit="Rename"
					onSubmit={async (data) => {
						await api("PATCH", path, { name: data.get("name") });
						await reload();
					}}
				>
					<Field
						label="Board name"
						name="name"
						defaultValue={board.name}
						maxLength={60}
						required
					/>
				</Form>
				<h2>Delete</h2>
				<p>This also deletes the saved results and stops the overlay links.</p>
				<Confirm
					label="Delete board"
					confirm="Delete permanently"
					onConfirm={() =>
						task.run(async () => {
							await api("DELETE", path);
							navigate("/");
						})
					}
				/>
			</section>
		</div>
	);
}
