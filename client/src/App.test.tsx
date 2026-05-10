import { render, screen } from "@testing-library/react";
import { config } from "process";
import React from "react";
import { Scorebug } from "./components/Scorebug";
import { Config, Match } from "./types";

const matchTest: Match = {
	homeTeam: "Home Team",
	awayTeam: "Away Team",
	homeScore: 0,
	awayScore: 0,
};

const gamesTest = [
	{
		homePlayer: "Home Player",
		awayPlayer: "Away Player",
		homeScore: 0,
		awayScore: 0,
		live: true,
	},
];

const configTest: Config = {
	matchType: "team",
	raceTo: 5,
	showTeamScore: true,
	showPlayerScore: true,
};

test("renders test match", () => {
	render(<Scorebug match={matchTest} config={configTest} games={gamesTest} />);
	const linkElement = screen.queryByText(/Home Team/i);
	expect(linkElement).toBeInTheDocument();
});

test("renders test match with team", () => {
	const configTest2: Config = { matchType: "team", raceTo: 5, showPlayerScore: true, showTeamScore: false };
	render(<Scorebug match={matchTest} config={configTest2} games={gamesTest} />);
	const linkElement = screen.queryByText(/Home Team/i);
	expect(linkElement).toBeNull();
});
