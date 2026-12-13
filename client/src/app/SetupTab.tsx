import { useState } from "react";
import type { Format, Game, Team } from "../types";
import { api, type MatchResult } from "./api";
import { matchLine } from "./Boards";
import type { TabProps } from "./Control";
import { Check, Choice, Confirm, Field, Form, formatDate, useLoad } from "./ui";

export function SetupTab({
	view,
	send,
	boardId,
}: TabProps & { boardId: string }) {
	const results = useLoad(() =>
		api<MatchResult[]>("GET", `/boards/${boardId}/results`),
	);
	// A new match changes the stored values, so the forms must start again.
	const [matches, setMatches] = useState(0);
	const newMatch = async (action: "keep" | "clear") => {
		await send({ type: "newMatch", action });
		setMatches((n) => n + 1);
		await results.reload();
	};

	return (
		<div className="columns" key={matches}>
			<div>
				<MatchForm view={view} send={send} />
				<section>
					<h2>Start again</h2>
					<p>
						The current score is saved in the results below. The overlay links
						do not change.
					</p>
					<div className="actions">
						<Confirm
							label="Rematch, same names"
							confirm="Clear the scores"
							onConfirm={() => newMatch("keep")}
						/>
						<Confirm
							label="New match"
							confirm="Clear scores and names"
							onConfirm={() => newMatch("clear")}
						/>
					</div>
				</section>
			</div>
			<div>
				<GamesForm view={view} send={send} />
				{!!results.data?.length && (
					<section>
						<h2>Results</h2>
						<ul className="list">
							{results.data.map((result) => (
								<li key={result.id}>
									<span>
										{matchLine(result.view)}
										<small>
											{[result.view.title, formatDate(result.endedAt)]
												.filter(Boolean)
												.join(", ")}
										</small>
									</span>
								</li>
							))}
						</ul>
					</section>
				)}
			</div>
		</div>
	);
}

function MatchForm({ view, send }: TabProps) {
	const [format, setFormat] = useState<Format>(view.format);
	const [saved, setSaved] = useState(false);
	const team = (data: FormData, side: "home" | "away"): Team => ({
		name: String(data.get(`${side}Name`) ?? view[side].name),
		short: String(data.get(`${side}Short`) ?? view[side].short),
		colour: String(data.get(`${side}Colour`) ?? view[side].colour),
	});
	return (
		<section onInput={() => setSaved(false)}>
			<h2>Match</h2>
			<Form
				submit={saved ? "Saved" : "Save match"}
				onSubmit={async (data) =>
					setSaved(
						await send({
							type: "match",
							match: {
								format,
								title: String(data.get("title")),
								subtitle: String(data.get("subtitle")),
								raceTo: Number(data.get("raceTo")),
								autoScore:
									format === "team"
										? data.get("autoScore") === "on"
										: view.autoScore,
								alternateBreak: data.get("alternateBreak") === "on",
								home: team(data, "home"),
								away: team(data, "away"),
							},
						}),
					)
				}
			>
				<Choice
					label="Format"
					value={format}
					options={[
						["team", "Team match"],
						["singles", "Singles"],
					]}
					onChange={(next) => {
						setFormat(next);
						setSaved(false);
					}}
				/>
				<Field
					label="Title"
					name="title"
					defaultValue={view.title}
					placeholder="Premier Division"
					maxLength={80}
				/>
				<Field
					label="Subtitle"
					name="subtitle"
					defaultValue={view.subtitle}
					placeholder="Week 6"
					maxLength={80}
				/>
				<Field
					label="Race to"
					name="raceTo"
					type="number"
					inputMode="numeric"
					min={1}
					max={50}
					defaultValue={view.raceTo}
					hint="The number of frames that wins one game."
					required
				/>
				{format === "team" &&
					(["home", "away"] as const).map((side) => (
						<div key={side} className="team-fields">
							<Field
								label={side === "home" ? "Home team" : "Away team"}
								name={`${side}Name`}
								defaultValue={view[side].name}
								maxLength={60}
								required
							/>
							<Field
								label="Short"
								name={`${side}Short`}
								defaultValue={view[side].short}
								maxLength={4}
							/>
							<Field
								label="Colour"
								name={`${side}Colour`}
								type="color"
								defaultValue={view[side].colour}
							/>
						</div>
					))}
				{format === "team" && (
					<Check
						label="Count the team score from the games won"
						name="autoScore"
						defaultChecked={view.autoScore}
					/>
				)}
				<Check
					label="The break alternates"
					name="alternateBreak"
					defaultChecked={view.alternateBreak}
				/>
			</Form>
		</section>
	);
}

function GamesForm({ view, send }: TabProps) {
	const singles = view.format === "singles";
	return (
		<section>
			<h2>{singles ? "Players" : "Games"}</h2>
			<p className="dim">Names are saved when you leave the box.</p>
			<ol className="games">
				{view.games.map((game, i) => (
					<li key={game.id}>
						<Names game={game} send={send} />
						{!singles && (
							<div className="actions">
								<button
									type="button"
									aria-label={`Move game ${i + 1} up`}
									disabled={i === 0}
									onClick={() =>
										send({ type: "moveGame", gameId: game.id, delta: -1 })
									}
								>
									Up
								</button>
								<button
									type="button"
									aria-label={`Move game ${i + 1} down`}
									disabled={i === view.games.length - 1}
									onClick={() =>
										send({ type: "moveGame", gameId: game.id, delta: 1 })
									}
								>
									Down
								</button>
								{view.games.length > 1 && (
									<Confirm
										label="Remove"
										confirm="Remove game"
										onConfirm={() =>
											send({ type: "removeGame", gameId: game.id })
										}
									/>
								)}
							</div>
						)}
					</li>
				))}
			</ol>
			{!singles && (
				<button type="button" onClick={() => send({ type: "addGame" })}>
					Add a game
				</button>
			)}
		</section>
	);
}

function Names({ game, send }: { game: Game; send: TabProps["send"] }) {
	const save = (side: "home" | "away", name: string) => {
		if (name.trim() === game[side]) return;
		send({
			type: "updateGame",
			gameId: game.id,
			game: {
				home: game.home,
				away: game.away,
				breaker: game.breaker,
				homeBalls: game.homeBalls,
				[side]: name,
			},
		});
	};
	return (
		<div className="names">
			{(["home", "away"] as const).map((side) => (
				<Field
					// Another scorer can change the name, and then the box follows.
					key={`${side}-${game[side]}`}
					label={side === "home" ? "Home player" : "Away player"}
					defaultValue={game[side]}
					maxLength={60}
					autoComplete="off"
					onBlur={(event) => save(side, event.target.value)}
				/>
			))}
		</div>
	);
}
