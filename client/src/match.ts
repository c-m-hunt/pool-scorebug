import type { Balls, Clock, Game, Layer, Side, View } from "./types";

export const liveGame = (view: View): Game | undefined =>
	view.games.find((game) => game.live);

/** The next game that is not finished, after the live one if there is one. */
export function nextGame(view: View): Game | undefined {
	const from = view.games.findIndex((game) => game.live) + 1;
	return [...view.games.slice(from), ...view.games.slice(0, from)].find(
		(game) => !game.winner && !game.live,
	);
}

export function ballsFor(game: Game, side: Side): Balls {
	if (!game.homeBalls || side === "home") return game.homeBalls;
	return game.homeBalls === "red" ? "yellow" : "red";
}

export const playerName = (game: Game, side: Side): string =>
	game[side] || (side === "home" ? "Home player" : "Away player");

export const leader = (score: View["score"]): Side | "" =>
	score.home === score.away ? "" : score.home > score.away ? "home" : "away";

export const clockRemaining = (clock: Clock, now: number): number =>
	clock.running ? Math.max(clock.endsAt - now, 0) : clock.remainingMs;

/** 65 -> "1:05", 3725 -> "1:02:05". Rounds up, so 0 means finished. */
export function formatTime(ms: number): string {
	const total = Math.ceil(Math.max(ms, 0) / 1000);
	const parts = [Math.floor(total / 60) % 60, total % 60];
	const hours = Math.floor(total / 3600);
	if (hours) parts.unshift(hours);
	return parts
		.map((n, i) => (i ? String(n).padStart(2, "0") : String(n)))
		.join(":");
}

/** Layers that take over the frame. A later one covers an earlier one. */
export const fullFrame: Layer[] = ["scoreboard", "versus", "result", "holding"];

/**
 * What the Program output shows. A full-frame layer replaces the small ones
 * while it is on, and they come back after it, so that an operator needs only
 * one switch for a player intro or a result.
 */
export function programShows(show: View["show"], layer: Layer): boolean {
	if (!show[layer]) return false;
	const top = fullFrame.findLast((l) => show[l]);
	return !top || layer === top || layer === "ticker";
}
