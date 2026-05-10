export interface Scorebug {
	match: Match;
	games: Game[];
	config: Config;
}

export type MatchType = "team" | "single";

export interface Config {
	matchType: MatchType;
	raceTo: number;
	showTeamScore: boolean;
	showPlayerScore: boolean;
	description?: string;
}

export interface Match {
	homeTeam: string;
	awayTeam: string;
	homeScore: number;
	awayScore: number;
	homeColour?: PlayingColour;
}

export interface Game {
	id?: string;
	homePlayer: string;
	awayPlayer: string;
	homeScore: number;
	awayScore: number;
	homeColour?: PlayingColour;
	live: boolean;
}

export type PlayingColour = "red" | "yellow";
