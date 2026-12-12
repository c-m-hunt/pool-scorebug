import { useEffect, useState } from "react";
import {
	ballsFor,
	clockRemaining,
	formatTime,
	leader,
	liveGame,
	playerName,
} from "../match";
import type { Game, Side, Team, View } from "../types";

export interface LayerProps {
	view: View;
	offset: number;
}

const sides: Side[] = ["home", "away"];

// ---- Parts ---------------------------------------------------------------

/** A number that pops when it changes. The key restarts the animation. */
function Digit({ value }: { value: number }) {
	const [first] = useState(value);
	const [changed, setChanged] = useState(false);
	useEffect(() => {
		if (value !== first) setChanged(true);
	}, [value, first]);
	return (
		<span key={value} className={changed ? "digit pop" : "digit"}>
			{value}
		</span>
	);
}

const Ball = ({ game, side }: { game: Game; side: Side }) => {
	const colour = ballsFor(game, side);
	return colour ? <span className={`ball ${colour}`} /> : null;
};

const BreakMark = ({ on }: { on: boolean }) =>
	on ? <span className="break">Break</span> : null;

/** Sets the size of a name from its length, so long ones stay on one line. */
const sizeFor = (text: string, size: number, room: number) => ({
	fontSize: `${Math.min(size, (size * room) / Math.max(text.length, 1))}rem`,
});

const teamStyle = (team: Team) =>
	({ "--team": team.colour }) as React.CSSProperties;

const heading = (view: View) =>
	[view.title, view.subtitle].filter(Boolean).join("  ·  ");

const isSingles = (view: View) => view.format === "singles";

/** Milliseconds since the epoch by the server's clock, updated while mounted. */
function useNow(offset: number, every = 100): number {
	const [now, setNow] = useState(() => Date.now() + offset);
	useEffect(() => {
		setNow(Date.now() + offset);
		const timer = setInterval(() => setNow(Date.now() + offset), every);
		return () => clearInterval(timer);
	}, [offset, every]);
	return now;
}

// ---- Match play ----------------------------------------------------------

export function Scorebug({ view }: LayerProps) {
	const game = liveGame(view);
	const singles = isSingles(view);
	return (
		<div className="scorebug panel">
			{singles ? (
				view.title && <div className="scorebug-title">{view.title}</div>
			) : (
				<div className="scorebug-match">
					<span>{view.home.name}</span>
					<b>
						<Digit value={view.score.home} />
						<i />
						<Digit value={view.score.away} />
					</b>
					<span>{view.away.name}</span>
				</div>
			)}
			{game && (
				<div
					className="scorebug-game"
					data-home={ballsFor(game, "home")}
					data-away={ballsFor(game, "away")}
				>
					<div className="scorebug-player home">
						<span style={sizeFor(playerName(game, "home"), 1.75, 20)}>
							{playerName(game, "home")}
						</span>
						<BreakMark on={game.breaking === "home" && !game.winner} />
					</div>
					<div className="scorebug-score">
						<Digit value={game.score.home} />
						<small>
							Race to
							<b>{view.raceTo}</b>
						</small>
						<Digit value={game.score.away} />
					</div>
					<div className="scorebug-player away">
						<BreakMark on={game.breaking === "away" && !game.winner} />
						<span style={sizeFor(playerName(game, "away"), 1.75, 20)}>
							{playerName(game, "away")}
						</span>
					</div>
				</div>
			)}
		</div>
	);
}

export function Corner({ view }: LayerProps) {
	const game = liveGame(view);
	return (
		<div className="corner panel">
			{sides.map((side) => (
				<div
					key={side}
					className="corner-row"
					style={teamStyle(view[side])}
					data-singles={isSingles(view)}
				>
					{!isSingles(view) && (
						<>
							<span className="corner-team">
								{view[side].short || view[side].name.slice(0, 3)}
							</span>
							<span className="corner-total">
								<Digit value={view.score[side]} />
							</span>
						</>
					)}
					{game && (
						<>
							<span className="corner-player">
								<span>{playerName(game, side)}</span>
								<Ball game={game} side={side} />
							</span>
							<span className="corner-score">
								<Digit value={game.score[side]} />
							</span>
						</>
					)}
				</div>
			))}
		</div>
	);
}

export function Race({ view }: LayerProps) {
	const game = liveGame(view);
	if (!game) return null;
	return (
		<div className="race panel">
			{sides.map((side) => (
				<div key={side} className="race-row" data-side={side}>
					<span className="race-name">{playerName(game, side)}</span>
					{/* One mark for each frame the player needs. */}
					{Array.from({ length: view.raceTo }, (_, i) => (
						<span
							key={`${side}-${i + 1}`}
							className={i < game.score[side] ? "pip won" : "pip"}
						/>
					))}
				</div>
			))}
		</div>
	);
}

export function ShotClock({ view, offset }: LayerProps) {
	const now = useNow(offset);
	const ms = clockRemaining(view.clock, now);
	const seconds = Math.ceil(ms / 1000);
	const part = Math.min(ms / (view.clock.seconds * 1000), 1);
	const around = 2 * Math.PI * 44;
	return (
		<div
			className="clock panel"
			data-urgent={seconds <= 5}
			data-running={view.clock.running}
		>
			<svg viewBox="0 0 100 100" aria-hidden="true">
				<circle cx="50" cy="50" r="44" />
				<circle
					className="hand"
					cx="50"
					cy="50"
					r="44"
					strokeDasharray={around}
					strokeDashoffset={around * (1 - part)}
				/>
			</svg>
			<span>{seconds}</span>
		</div>
	);
}

// ---- Match overview ------------------------------------------------------

export function Scoreboard({ view }: LayerProps) {
	return (
		<div className="scoreboard panel" data-many={view.games.length > 8}>
			{heading(view) && <div className="eyebrow">{heading(view)}</div>}
			{!isSingles(view) && (
				<div className="scoreboard-teams">
					{sides.map((side) => (
						<div key={side} data-side={side} style={teamStyle(view[side])}>
							<span style={sizeFor(view[side].name, 3, 18)}>
								{view[side].name}
							</span>
							<b>
								<Digit value={view.score[side]} />
							</b>
						</div>
					))}
				</div>
			)}
			<div className="scoreboard-games">
				{view.games.map((game) => (
					<div key={game.id} className="scoreboard-game" data-live={game.live}>
						<span data-lost={game.winner === "away"}>
							{playerName(game, "home")}
						</span>
						<Ball game={game} side="home" />
						<b>
							{game.score.home}
							<i>–</i>
							{game.score.away}
						</b>
						<Ball game={game} side="away" />
						<span data-lost={game.winner === "home"}>
							{playerName(game, "away")}
						</span>
					</div>
				))}
			</div>
			<div className="scoreboard-foot">Race to {view.raceTo}</div>
		</div>
	);
}

export function Sidebar({ view }: LayerProps) {
	return (
		<div className="sidebar panel">
			{heading(view) && <div className="eyebrow">{heading(view)}</div>}
			{!isSingles(view) && (
				<div className="sidebar-teams">
					{sides.map((side) => (
						<div key={side} style={teamStyle(view[side])}>
							<span>{view[side].name}</span>
							<b>
								<Digit value={view.score[side]} />
							</b>
						</div>
					))}
				</div>
			)}
			<div className="sidebar-games">
				{view.games.map((game) => (
					<div
						key={game.id}
						className="sidebar-game"
						data-live={game.live}
						data-done={!!game.winner}
					>
						{sides.map((side) => (
							<div key={side} data-lost={!!game.winner && game.winner !== side}>
								<span>{playerName(game, side)}</span>
								<Ball game={game} side={side} />
								<b>{game.score[side]}</b>
							</div>
						))}
					</div>
				))}
			</div>
		</div>
	);
}

// ---- Full-frame cards ----------------------------------------------------

export function Versus({ view }: LayerProps) {
	const game = liveGame(view);
	if (!game) return null;
	// Both names get the same size, set by the longest word, and can wrap.
	const words = sides.flatMap((side) => playerName(game, side).split(/\s+/));
	const longest = words.reduce((a, b) => (b.length > a.length ? b : a));
	const size = sizeFor(longest, 6, 14);
	return (
		<div className="versus card">
			{heading(view) && <div className="eyebrow">{heading(view)}</div>}
			<div className="versus-players">
				{sides.map((side) => (
					<div key={side} data-side={side} style={teamStyle(view[side])}>
						<strong style={size}>{playerName(game, side)}</strong>
						{!isSingles(view) && <span>{view[side].name}</span>}
					</div>
				))}
				<i className="versus-v">v</i>
			</div>
			<div className="card-foot">Race to {view.raceTo}</div>
		</div>
	);
}

export function Result({ view }: LayerProps) {
	const singles = isSingles(view);
	const game = view.games[0];
	const name = (side: Side) =>
		singles ? playerName(game, side) : view[side].name;
	const ahead = leader(view.score);
	let line = "Level";
	if (ahead) line = `${name(ahead)} ${view.complete ? "win" : "lead"}`;
	// A team is plural and a player is not.
	if (ahead && singles) line += "s";
	if (!ahead && view.complete) line = "Match drawn";

	return (
		<div className="result card">
			<div className="eyebrow">
				{view.complete ? "Final score" : "Score so far"}
			</div>
			<div className="result-line" style={sizeFor(line, 4.5, 22)}>
				{line}
			</div>
			<div className="result-score">
				{sides.map((side) => (
					<div
						key={side}
						data-side={side}
						data-behind={!!ahead && ahead !== side}
						style={teamStyle(view[side])}
					>
						<span style={sizeFor(name(side), 2, 18)}>{name(side)}</span>
						<b>{view.score[side]}</b>
					</div>
				))}
			</div>
			{heading(view) && <div className="card-foot">{heading(view)}</div>}
		</div>
	);
}

export function Holding({ view, offset }: LayerProps) {
	const now = useNow(offset, 250);
	const left = view.countdownTo - now;
	const singles = isSingles(view);
	const game = view.games[0];
	return (
		<div className="holding">
			{heading(view) && <div className="eyebrow">{heading(view)}</div>}
			<div
				className="holding-title"
				style={sizeFor(view.holding.title || "Starting soon", 8, 16)}
			>
				{view.holding.title || "Starting soon"}
			</div>
			{view.holding.subtitle && (
				<div className="holding-subtitle">{view.holding.subtitle}</div>
			)}
			{view.countdownTo > 0 && left > 0 && (
				<div className="holding-time">{formatTime(left)}</div>
			)}
			<div className="holding-match">
				<span>{singles ? playerName(game, "home") : view.home.name}</span>
				<i>v</i>
				<span>{singles ? playerName(game, "away") : view.away.name}</span>
			</div>
			<span className="holding-ball red" />
			<span className="holding-ball yellow" />
		</div>
	);
}

// ---- Text ----------------------------------------------------------------

export function LowerThird({ view }: LayerProps) {
	const { title, subtitle } = view.lowerThird;
	if (!title && !subtitle) return null;
	return (
		<div className="lowerthird panel">
			{title && <strong style={sizeFor(title, 2.25, 26)}>{title}</strong>}
			{subtitle && <span>{subtitle}</span>}
		</div>
	);
}

export function Ticker({ view }: LayerProps) {
	if (!view.ticker) return null;
	// The time depends on the length, so that the speed is always the same.
	const style = { animationDuration: `${20 + view.ticker.length * 0.12}s` };
	return (
		<div className="ticker panel">
			<div key={view.ticker} style={style}>
				{view.ticker}
			</div>
		</div>
	);
}
