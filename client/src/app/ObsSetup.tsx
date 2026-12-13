import { useState } from "react";
import { withObs } from "../obs/client";
import { cameraScene, scenes, setUpScenes } from "../obs/setup";
import { Field, Form } from "./ui";

/** Makes the scenes in the OBS that runs on this computer. */
export function ObsSetup({ overlayUrl }: { overlayUrl: string }) {
	const [done, setDone] = useState("");
	return (
		<section>
			<h2>Set up OBS</h2>
			<p>
				Adds {scenes.length + 1} scenes to your current scene collection, with
				all the overlays of this board. Your own scenes do not change.
			</p>
			<ol>
				<li>Open this page on the computer that runs OBS.</li>
				<li>
					In OBS, open <strong>Tools → WebSocket Server Settings</strong> and
					enable the server.
				</li>
				<li>
					Select <strong>Show Connect Info</strong> and copy the password here.
				</li>
			</ol>
			<Form
				submit="Set up OBS"
				onSubmit={async (data) => {
					setDone("");
					const { added } = await withObs(
						Number(data.get("port")),
						String(data.get("password")),
						(request) => setUpScenes(request, overlayUrl),
					);
					setDone(
						added
							? `Done. OBS has ${added} new ${added === 1 ? "scene" : "scenes"}. Add your camera to the scene "${cameraScene}", and it shows in all the others.`
							: "Done. All the scenes were there already, and they now show this board.",
					);
				}}
			>
				<Field
					label="OBS server password"
					name="password"
					type="password"
					autoComplete="off"
					hint="It stays in this browser. We do not send or save it."
				/>
				<Field
					label="Port"
					name="port"
					type="number"
					min={1}
					max={65535}
					defaultValue={4455}
					required
				/>
			</Form>
			<p role="status">{done}</p>
			<details>
				<summary>What it adds</summary>
				<ul>
					<li>
						<strong>{cameraScene}</strong>: empty, for your camera
					</li>
					{scenes.map((s) => (
						<li key={s.name}>
							<strong>{s.name}</strong>: {s.about}
						</li>
					))}
				</ul>
				<p className="dim">
					Some scenes also have hidden overlays, for example the shot clock. Use
					the eye icon in OBS to show them.
				</p>
			</details>
			<p className="dim">
				Use Chrome, Edge or Firefox. Safari blocks connections to OBS. Do this
				again after you replace the links, or to change OBS to another board.
			</p>
		</section>
	);
}
