import { expect, test } from "vitest";
import {
	ballsFor,
	clockRemaining,
	formatTime,
	leader,
	nextGame,
	programShows,
} from "./match";
import type { Game, View } from "./types";

const game = (id: string, over: Partial<Game> = {}): Game => ({
	id,
	home: "",
	away: "",
	frames: [],
	breaker: "",
	homeBalls: "",
	score: { home: 0, away: 0 },
	winner: "",
	live: false,
	breaking: "",
	decider: false,
	...over,
});
const view = (...games: Game[]) => ({ games }) as View;

test("the next game skips finished ones and wraps round", () => {
	const a = game("a");
	const b = game("b", { live: true, winner: "home" });
	const c = game("c", { winner: "away" });
	expect(nextGame(view(a, b, c))?.id).toBe("a");
	expect(nextGame(view(a, b, game("d")))?.id).toBe("d");
	expect(nextGame(view(b, c))).toBeUndefined();
	expect(nextGame(view(a))?.id).toBe("a");
});

test("the away player has the other colour", () => {
	expect(ballsFor(game("a", { homeBalls: "red" }), "away")).toBe("yellow");
	expect(ballsFor(game("a", { homeBalls: "yellow" }), "home")).toBe("yellow");
	expect(ballsFor(game("a"), "away")).toBe("");
});

test("times", () => {
	expect(formatTime(65_000)).toBe("1:05");
	expect(formatTime(3_725_000)).toBe("1:02:05");
	expect(formatTime(200)).toBe("0:01");
	expect(formatTime(-5)).toBe("0:00");
	const clock = { seconds: 30, running: true, endsAt: 1000, remainingMs: 9 };
	expect(clockRemaining(clock, 400)).toBe(600);
	expect(clockRemaining(clock, 4000)).toBe(0);
	expect(clockRemaining({ ...clock, running: false }, 0)).toBe(9);
});

test("a level score has no leader", () => {
	expect(leader({ home: 2, away: 2 })).toBe("");
	expect(leader({ home: 1, away: 2 })).toBe("away");
});

test("a full-frame layer replaces the small ones but not the ticker", () => {
	const show = { scorebug: true, ticker: true };
	expect(programShows(show, "scorebug")).toBe(true);
	expect(programShows(show, "corner")).toBe(false);
	const full = { ...show, versus: true, holding: true };
	expect(programShows(full, "scorebug")).toBe(false);
	expect(programShows(full, "versus")).toBe(false);
	expect(programShows(full, "holding")).toBe(true);
	expect(programShows(full, "ticker")).toBe(true);
});
