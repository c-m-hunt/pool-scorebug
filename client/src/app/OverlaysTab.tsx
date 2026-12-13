import { useState } from "react";
import { type Caption, type Layer, layers, type Theme } from "../types";
import { api, type Board } from "./api";
import type { TabProps } from "./Control";
import { ObsSetup } from "./ObsSetup";
import { Choice, Confirm, Copy, ErrorText, Field, Form, useTask } from "./ui";

const about: Record<Layer, [name: string, text: string]> = {
	scorebug: ["Scorebug", "The bar at the bottom: match score and live game"],
	corner: ["Corner bug", "A small score box in the corner"],
	scoreboard: ["Scoreboard", "All the games, full frame"],
	sidebar: ["Sidebar", "All the games, in a column at the side"],
	versus: ["Player intro", "The two players of the live game, full frame"],
	result: ["Result", "Who won, or who leads, full frame"],
	race: ["Race", "Frames won by each player, against the target"],
	clock: [
		"Shot clock",
		"The countdown for each shot. Switch it on to get its buttons on the Score tab",
	],
	lowerthird: ["Lower third", "A caption for a name or a message"],
	ticker: ["Ticker", "A line of text that scrolls across the bottom"],
	holding: ["Holding screen", "A full screen for before and after the match"],
};

const themeNames: [Theme, string][] = [
	["pulse", "Pulse (black and white)"],
	["chalk", "Chalk (light)"],
	["baize", "Baize (green)"],
];

export function OverlaysTab({
	view,
	send,
	board,
	onLinkReplaced,
}: TabProps & { board: Board; onLinkReplaced: () => unknown }) {
	const links = useTask();
	const program = `${board.overlayUrl}/program`;
	return (
		<div className="columns overlays">
			<div>
				<section>
					<h2>On the stream now</h2>
					<div className="preview">
						<iframe key={program} src={program} title="Program output" />
					</div>
					<p className="dim">
						A full-frame overlay hides the small ones while it is on.
					</p>
					<ul className="switches">
						{layers.map((layer) => {
							const on = !!view.show[layer];
							const [name, text] = about[layer];
							return (
								<li key={layer}>
									<button
										type="button"
										role="switch"
										aria-checked={on}
										onClick={() => send({ type: "show", layer, on: !on })}
									>
										<strong>{name}</strong>
										<small>{text}</small>
									</button>
								</li>
							);
						})}
					</ul>
					<Choice
						label="Theme"
						value={view.theme}
						options={themeNames}
						onChange={(text) => send({ type: "theme", text })}
					/>
				</section>
			</div>
			<div>
				<ObsSetup overlayUrl={board.overlayUrl} />
				<section>
					<h2>Links for OBS</h2>
					<p>
						To set OBS up by hand, add a browser source of 1920 × 1080 with the
						Program link. The switches on this page then control what it shows.
					</p>
					<div className="link">
						<strong>Program</strong>
						<Copy text={program} label="Copy link" />
					</div>
					<details>
						<summary>One link for each overlay</summary>
						<p>
							Use these to control the overlays with OBS scenes. Each one is
							always visible. Add <code>?side=left</code> or{" "}
							<code>?side=right</code> to move one that sits at an edge.
						</p>
						{layers.map((layer) => (
							<div key={layer} className="link">
								<span>{about[layer][0]}</span>
								<Copy text={`${board.overlayUrl}/${layer}`} label="Copy link" />
							</div>
						))}
					</details>
					<p className="dim">
						Any person with a link can see the overlays, but cannot change them.
					</p>
					{board.owned && (
						<Confirm
							label="Replace the links"
							confirm="Stop the old links now"
							onConfirm={() =>
								links.run(async () => {
									await api("POST", `/boards/${board.id}/overlay-token`, {});
									await onLinkReplaced();
								})
							}
						/>
					)}
					<ErrorText>{links.error}</ErrorText>
				</section>
				<CaptionForm
					heading="Lower third"
					value={view.lowerThird}
					onSave={(caption) => send({ type: "lowerThird", caption })}
				/>
				<TextForm value={view.ticker} send={send} />
				<CaptionForm
					heading="Holding screen"
					value={view.holding}
					onSave={(caption) => send({ type: "holding", caption })}
				/>
				<section>
					<h2>Countdown on the holding screen</h2>
					<Form
						submit="Start countdown"
						onSubmit={(data) =>
							send({
								type: "countdown",
								seconds: Math.round(Number(data.get("minutes")) * 60),
							})
						}
					>
						<Field
							label="Minutes"
							name="minutes"
							type="number"
							inputMode="decimal"
							min={0.5}
							max={360}
							step={0.5}
							defaultValue={10}
							required
						/>
					</Form>
					{view.countdownTo > 0 && (
						<button
							type="button"
							onClick={() => send({ type: "countdown", seconds: 0 })}
						>
							Remove countdown
						</button>
					)}
				</section>
			</div>
		</div>
	);
}

function CaptionForm({
	heading,
	value,
	onSave,
}: {
	heading: string;
	value: Caption;
	onSave: (caption: Caption) => Promise<boolean>;
}) {
	const [saved, setSaved] = useState(false);
	return (
		<section onInput={() => setSaved(false)}>
			<h2>{heading} text</h2>
			<Form
				submit={saved ? "Saved" : "Save text"}
				onSubmit={async (data) =>
					setSaved(
						await onSave({
							title: String(data.get("title")),
							subtitle: String(data.get("subtitle")),
						}),
					)
				}
			>
				<Field
					label="Title"
					name="title"
					defaultValue={value.title}
					maxLength={80}
				/>
				<Field
					label="Subtitle"
					name="subtitle"
					defaultValue={value.subtitle}
					maxLength={80}
				/>
			</Form>
		</section>
	);
}

function TextForm({ value, send }: { value: string; send: TabProps["send"] }) {
	const [saved, setSaved] = useState(false);
	return (
		<section onInput={() => setSaved(false)}>
			<h2>Ticker text</h2>
			<Form
				submit={saved ? "Saved" : "Save text"}
				onSubmit={async (data) =>
					setSaved(
						await send({ type: "ticker", text: String(data.get("text")) }),
					)
				}
			>
				<Field label="Text" name="text" defaultValue={value} maxLength={400} />
			</Form>
		</section>
	);
}
