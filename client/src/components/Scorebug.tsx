import { useEffect, useRef } from "react";
import { Scorebug as ScorebugProps } from "../types";

const usePopOnChange = (value: number) => {
	const ref = useRef<HTMLDivElement>(null);
	const prev = useRef(value);
	useEffect(() => {
		if (prev.current !== value && ref.current) {
			ref.current.classList.remove("pop");
			void ref.current.offsetWidth;
			ref.current.classList.add("pop");
		}
		prev.current = value;
	}, [value]);
	return ref;
};

const useHaloOnChange = (...values: number[]) => {
	const ref = useRef<HTMLDivElement>(null);
	const prev = useRef(values.join(","));
	useEffect(() => {
		const key = values.join(",");
		if (prev.current !== key && ref.current) {
			const el = ref.current;
			el.classList.add("halo");
			const t = setTimeout(() => el.classList.remove("halo"), 600);
			prev.current = key;
			return () => clearTimeout(t);
		}
		prev.current = key;
	}, [values]);
	return ref;
};

export const Scorebug = ({ match, config, games }: ScorebugProps) => {
	if (config.matchType === "single") {
		return <SingleScorebug match={match} config={config} games={games} />;
	}
	return <TeamScorebug match={match} config={config} games={games} />;
};

const SingleScorebug = ({ match, config }: ScorebugProps) => {
	const homeColorClass = match.homeColour
		? `home-color-${match.homeColour}`
		: "";
	const homeRef = usePopOnChange(match.homeScore);
	const awayRef = usePopOnChange(match.awayScore);
	const bugRef = useHaloOnChange(match.homeScore, match.awayScore);

	return (
		<div className="scorebug scorebug-single" ref={bugRef}>
			{config.raceTo > 0 && (
				<div className="scorebug-raceto">Race to {config.raceTo}</div>
			)}
			<div className={`scorebug-game ${homeColorClass}`}>
				<div className="scorebug-game-player">{match.homeTeam}</div>
				<div className="score">
					<div ref={homeRef}>{match.homeScore}</div>
					<div ref={awayRef}>{match.awayScore}</div>
				</div>
				<div className="scorebug-game-player">{match.awayTeam}</div>
			</div>
		</div>
	);
};

const TeamScorebug = ({ match, config, games }: ScorebugProps) => {
	const liveGames = games ? games.filter((game) => game.live) : [];
	const liveGame = liveGames.length > 0 ? liveGames[0] : null;
	const homeColorClass = liveGame?.homeColour
		? `home-color-${liveGame.homeColour}`
		: "";

	const matchHomeRef = usePopOnChange(match.homeScore);
	const matchAwayRef = usePopOnChange(match.awayScore);
	const gameHomeRef = usePopOnChange(liveGame?.homeScore ?? 0);
	const gameAwayRef = usePopOnChange(liveGame?.awayScore ?? 0);
	const bugRef = useHaloOnChange(
		match.homeScore,
		match.awayScore,
		liveGame?.homeScore ?? 0,
		liveGame?.awayScore ?? 0,
	);

	return (
		<div className="scorebug" ref={bugRef}>
			{config.showTeamScore && (
				<div className="scorebug-match">
					<div className="scorebug-match-team">{match.homeTeam}</div>
					<div className="score">
						<div ref={matchHomeRef}>{match.homeScore}</div>
						<div ref={matchAwayRef}>{match.awayScore}</div>
					</div>
					<div className="scorebug-match-team">{match.awayTeam}</div>
				</div>
			)}
			{liveGame && (
				<div className={`scorebug-game ${homeColorClass}`}>
					<div className="scorebug-game-player">{liveGame.homePlayer}</div>
					<div className="score">
						<div ref={gameHomeRef}>{liveGame.homeScore}</div>
						<div ref={gameAwayRef}>{liveGame.awayScore}</div>
					</div>
					<div className="scorebug-game-player">{liveGame.awayPlayer}</div>
				</div>
			)}
		</div>
	);
};
