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

/** Keeps its place when the colours are not known, so that names do not move. */
const Ball = ({ game, side }: { game: Game; side: Side }) => (
	<span className={`ball ${ballsFor(game, side)}`} />
);

/** The cue ball marks the player who breaks. */
const CueBall = ({ game, side }: { game: Game; side: Side }) => (
	<span
		className={game.breaking === side && !game.winner ? "ball cue" : "ball"}
	/>
);

/** Sets the size of a name from its length, so long ones stay on one line. */
const sizeFor = (text: string, size: number, room: number) => ({
	fontSize: `${Math.min(size, (size * room) / Math.max(text.length, 1))}rem`,
});

const longestWord = (...texts: string[]) =>
	texts
		.flatMap((text) => text.split(/\s+/))
		.reduce((a, b) => (b.length > a.length ? b : a));

const channels = (colour: string) =>
	[1, 3, 5].map((i) => Number.parseInt(colour.slice(i, i + 2), 16));

/** White text, unless the colour of the team is too light for it. */
function textOn(colour: string): string {
	const [r, g, b] = channels(colour).map((value) => {
		const c = value / 255;
		return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
	});
	const contrast = 1.05 / (0.2126 * r + 0.7152 * g + 0.0722 * b + 0.05);
	return contrast < 3 ? "#14181d" : "#ffffff";
}

const teamStyle = (team: Team) =>
	({
		"--team-rgb": channels(team.colour).join(", "),
		"--on-team": textOn(team.colour),
	}) as React.CSSProperties;

const shortName = (team: Team) => team.short || team.name.slice(0, 3);

const heading = (view: View) =>
	[view.title, view.subtitle].filter(Boolean).join("  ·  ");

const isSingles = (view: View) => view.format === "singles";

/** The name of the side that the match score belongs to. */
const sideName = (view: View, side: Side) =>
	isSingles(view) ? playerName(view.games[0], side) : view[side].name;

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
	return (
		<div className="scorebug">
			{isSingles(view) ? (
				heading(view) && <div className="scorebug-title">{heading(view)}</div>
			) : (
				<div className="scorebug-match">
					{sides.map((side) => (
						<div
							key={side}
							className="scorebug-team"
							data-side={side}
							style={teamStyle(view[side])}
						>
							<span style={sizeFor(view[side].name, 1.75, 26)}>
								{view[side].name}
							</span>
							<b>
								<Digit value={view.score[side]} />
							</b>
						</div>
					))}
					<div className="scorebug-event">
						<span>{view.subtitle || view.title}</span>
					</div>
				</div>
			)}
			{game && (
				<div className="scorebug-game">
					{sides.map((side) => (
						<div
							key={side}
							className="scorebug-player"
							data-side={side}
							data-lost={!!game.winner && game.winner !== side}
						>
							<Ball game={game} side={side} />
							<span style={sizeFor(playerName(game, side), 2.625, 14)}>
								{playerName(game, side)}
							</span>
							<CueBall game={game} side={side} />
							<b>
								<Digit value={game.score[side]} />
							</b>
						</div>
					))}
					<div className="scorebug-race">
						{game.decider ? "Decider" : `Race to ${view.raceTo}`}
					</div>
				</div>
			)}
		</div>
	);
}

export function Corner({ view }: LayerProps) {
	const game = liveGame(view);
	return (
		<div className="corner">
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
								<span style={sizeFor(shortName(view[side]), 1.35, 3.4)}>
									{shortName(view[side])}
								</span>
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
		<div className="race">
			{sides.map((side) => (
				<div key={side} className="race-row" style={teamStyle(view[side])}>
					<span className="race-name">{playerName(game, side)}</span>
					<div className="race-pips">
						{/* One mark for each frame the player needs. */}
						{Array.from({ length: view.raceTo }, (_, i) => (
							<span
								key={`${side}-${i + 1}`}
								className={i < game.score[side] ? "pip won" : "pip"}
							/>
						))}
					</div>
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
	return (
		<div
			className="clock"
			data-urgent={seconds <= 5}
			data-running={view.clock.running}
		>
			<span>{seconds}</span>
			<i style={{ transform: `scaleX(${part})` }} />
		</div>
	);
}

// ---- Match overview ------------------------------------------------------

/** The two names and the score, for the top of a full-frame overlay. */
function Header({ view, middle }: { view: View; middle: string[] }) {
	const ahead = view.complete && leader(view.score);
	// A long name wraps to a second line before it gets smaller.
	const size = (name: string) => {
		const word = longestWord(name).length;
		return sizeFor(name, Math.min(3.4, (3.4 * 13) / word), 24);
	};
	return (
		<div className="header">
			{sides.map((side) => (
				<div
					key={side}
					data-side={side}
					data-lost={!!ahead && ahead !== side}
					style={teamStyle(view[side])}
				>
					<span style={size(sideName(view, side))}>{sideName(view, side)}</span>
					<b>
						<Digit value={view.score[side]} />
					</b>
				</div>
			))}
			<div className="header-middle">
				{middle.filter(Boolean).map((line) => (
					<span key={line} style={sizeFor(line, 1.75, 15)}>
						{line}
					</span>
				))}
			</div>
		</div>
	);
}

export function Scoreboard({ view }: LayerProps) {
	const many = view.games.length > 8;
	const rows = many ? Math.ceil(view.games.length / 2) : view.games.length;
	return (
		<div className="scoreboard" data-many={many}>
			<Header
				view={view}
				middle={[view.title, view.subtitle, `Race to ${view.raceTo}`]}
			/>
			<div
				className="scoreboard-games"
				style={{ "--rows": rows } as React.CSSProperties}
			>
				{view.games.map((game) => (
					<div key={game.id} className="scoreboard-game" data-live={game.live}>
						{sides.map((side) => (
							<div
								key={side}
								data-side={side}
								data-lost={!!game.winner && game.winner !== side}
							>
								<Ball game={game} side={side} />
								<span>{playerName(game, side)}</span>
								{/* A game that has not started has no score to show. */}
								<b>
									{(game.frames.length > 0 || game.live) && game.score[side]}
								</b>
							</div>
						))}
					</div>
				))}
			</div>
		</div>
	);
}

export function Sidebar({ view }: LayerProps) {
	return (
		<div className="sidebar">
			{heading(view) && <div className="sidebar-event">{heading(view)}</div>}
			{!isSingles(view) && (
				<div className="sidebar-teams">
					{sides.map((side) => (
						<div key={side} style={teamStyle(view[side])}>
							<span style={sizeFor(view[side].name, 1.6, 26)}>
								{view[side].name}
							</span>
							<b>
								<Digit value={view.score[side]} />
							</b>
						</div>
					))}
				</div>
			)}
			<div className="sidebar-games">
				{view.games.map((game) => (
					<div key={game.id} className="sidebar-game" data-live={game.live}>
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
	const longest = longestWord(...sides.map((side) => playerName(game, side)));
	const size = sizeFor(longest, 5.5, 11);
	return (
		<div className="card">
			<div className="versus">
				{heading(view) && <div className="versus-event">{heading(view)}</div>}
				{sides.map((side) => (
					<div
						key={side}
						className="versus-player"
						data-side={side}
						style={teamStyle(view[side])}
					>
						<span style={sizeFor(view[side].name, 2.25, 24)}>
							{!isSingles(view) && view[side].name}
						</span>
						<strong style={size}>{playerName(game, side)}</strong>
					</div>
				))}
				<div className="versus-middle">
					<i>v</i>
					<span>Race to {view.raceTo}</span>
				</div>
			</div>
		</div>
	);
}

export function Result({ view }: LayerProps) {
	const ahead = leader(view.score);
	let line = "Level";
	if (ahead)
		line = `${sideName(view, ahead)} ${view.complete ? "win" : "lead"}`;
	// A team is plural and a player is not.
	if (ahead && isSingles(view)) line += "s";
	if (!ahead && view.complete) line = "Match drawn";

	return (
		<div className="card light">
			<div className="result">
				<div className="result-line" style={sizeFor(line, 5, 25)}>
					{line}
				</div>
				<Header
					view={view}
					middle={[view.complete ? "Final score" : "Score so far"]}
				/>
				{heading(view) && <div className="result-event">{heading(view)}</div>}
			</div>
		</div>
	);
}

export function Holding({ view, offset }: LayerProps) {
	const now = useNow(offset, 250);
	const left = view.countdownTo - now;
	return (
		<div className="holding">
			{heading(view) && <div className="holding-event">{heading(view)}</div>}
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
				{sides.map((side) => (
					<div key={side} data-side={side} style={teamStyle(view[side])}>
						<span style={sizeFor(sideName(view, side), 3.5, 22)}>
							{sideName(view, side)}
						</span>
					</div>
				))}
				<i>v</i>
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
		<div className="lowerthird">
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
		<div className="ticker">
			<div key={view.ticker} style={style}>
				{view.ticker}
			</div>
		</div>
	);
}
