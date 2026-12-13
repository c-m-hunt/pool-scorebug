// The wire format. Keep in step with server/internal/match.

export type Side = "home" | "away";
export type Balls = "" | "red" | "yellow";
export type Format = "team" | "singles";

export interface Team {
	name: string;
	short: string;
	colour: string;
}

export interface Score {
	home: number;
	away: number;
}

export interface Game {
	id: string;
	home: string;
	away: string;
	frames: Side[];
	/** Who broke in the first frame. */
	breaker: Side | "";
	homeBalls: Balls;
	score: Score;
	winner: Side | "";
	live: boolean;
	/** Who breaks in the current frame. */
	breaking: Side | "";
	/** The next frame wins the game for either player. */
	decider: boolean;
}

export interface Caption {
	title: string;
	subtitle: string;
}

export interface Clock {
	seconds: number;
	running: boolean;
	endsAt: number;
	remainingMs: number;
}

export interface MatchFields {
	format: Format;
	title: string;
	subtitle: string;
	raceTo: number;
	autoScore: boolean;
	alternateBreak: boolean;
	home: Team;
	away: Team;
}

export interface View extends MatchFields {
	score: Score;
	games: Game[];
	complete: boolean;
	show: Partial<Record<Layer, boolean>>;
	lowerThird: Caption;
	holding: Caption;
	countdownTo: number;
	ticker: string;
	clock: Clock;
	theme: Theme;
}

export const layers = [
	"scorebug",
	"corner",
	"scoreboard",
	"sidebar",
	"versus",
	"result",
	"race",
	"clock",
	"lowerthird",
	"ticker",
	"holding",
] as const;
export type Layer = (typeof layers)[number];

export const themes = ["pulse", "chalk", "baize"] as const;
export type Theme = (typeof themes)[number];

export type GameFields = Pick<Game, "home" | "away" | "breaker" | "homeBalls">;

export type Op =
	| { type: "match"; match: MatchFields }
	| { type: "addGame"; game?: GameFields }
	| { type: "updateGame"; gameId: string; game: GameFields }
	| { type: "removeGame"; gameId: string }
	| { type: "moveGame"; gameId: string; delta: 1 | -1 }
	| { type: "live"; gameId: string }
	| { type: "frame"; gameId: string; side: Side; delta: 1 | -1 }
	| { type: "teamScore"; side: Side; delta: 1 | -1 }
	| { type: "show"; layer: Layer; on: boolean }
	| { type: "lowerThird" | "holding"; caption: Caption }
	| { type: "ticker" | "theme"; text: string }
	| { type: "countdown"; seconds: number }
	| {
			type: "clock";
			action: "start" | "restart" | "stop" | "reset" | "extend";
			seconds?: number;
	  }
	| { type: "newMatch"; action: "keep" | "clear" };

export interface StateMessage {
	rev: number;
	now: number;
	view: View;
}
