import type { Layer } from "../types";
import type { Request } from "./client";

type Output = Layer | "program";

interface Scene {
	name: string;
	about: string;
	camera?: boolean;
	/** Overlays from back to front. */
	overlays: Output[];
	/** Added but hidden. The eye icon in OBS shows them. */
	hidden?: Output[];
}

// Scenes and sources share one set of names in OBS. The prefix keeps these away
// from what the person already has.
export const cameraScene = "Pool: Camera";

export const scenes: Scene[] = [
	{
		name: "Pool: Phone control",
		about: "Camera with the Program overlay, controlled from this page",
		camera: true,
		overlays: ["program"],
	},
	{
		name: "Pool: Match",
		about: "Camera with the scorebug",
		camera: true,
		overlays: ["scorebug"],
		hidden: ["race", "clock", "lowerthird"],
	},
	{
		name: "Pool: Corner bug",
		about: "Camera with the small score box",
		camera: true,
		overlays: ["corner"],
		hidden: ["clock", "lowerthird", "ticker"],
	},
	{
		name: "Pool: All games",
		about: "Camera with all the games at the side",
		camera: true,
		overlays: ["sidebar"],
		hidden: ["clock"],
	},
	{
		name: "Pool: Player intro",
		about: "The two players of the live game",
		camera: true,
		overlays: ["versus"],
	},
	{
		name: "Pool: Scoreboard",
		about: "All the games, full frame",
		camera: true,
		overlays: ["scoreboard"],
	},
	{
		name: "Pool: Result",
		about: "Who won, or who leads",
		camera: true,
		overlays: ["result"],
	},
	{
		name: "Pool: Holding",
		about: "Before and after the match",
		overlays: ["holding"],
	},
];

export const inputName = (output: Output) => `Pool overlay: ${output}`;

/**
 * Makes the scenes and sources that are missing, and points the sources to this
 * board. It deletes nothing and does not move or show what is already there, so
 * it is safe to run again, also during a stream.
 */
export async function setUpScenes(
	request: Request,
	overlayUrl: string,
): Promise<{ added: number }> {
	const { inputKinds } = await request<{ inputKinds: string[] }>(
		"GetInputKindList",
		{ unversioned: true },
	);
	if (!inputKinds.includes("browser_source"))
		throw new Error("This OBS does not have browser sources");

	const { baseWidth, baseHeight } = await request<{
		baseWidth: number;
		baseHeight: number;
	}>("GetVideoSettings");
	// The overlays are 16:9 and scale with their width, so this stays sharp.
	const scale = Math.min(baseWidth / 1920, baseHeight / 1080);
	const width = Math.round(1920 * scale);
	const height = Math.round(1080 * scale);

	const current = await request<{ scenes: { sceneName: string }[] }>(
		"GetSceneList",
	);
	const haveScenes = new Set(current.scenes.map((s) => s.sceneName));
	const { inputs } = await request<{
		inputs: { inputName: string; unversionedInputKind: string }[];
	}>("GetInputList");
	const haveInputs = new Map(
		inputs.map((i) => [i.inputName, i.unversionedInputKind]),
	);

	// Look for a name that is in use before any change.
	const outputs = new Set(
		scenes.flatMap((s) => [...s.overlays, ...(s.hidden ?? [])]),
	);
	for (const name of [cameraScene, ...scenes.map((s) => s.name)])
		if (haveInputs.has(name)) throw inUse(name);
	for (const name of [...outputs].map(inputName))
		if (
			haveScenes.has(name) ||
			(haveInputs.get(name) ?? "browser_source") !== "browser_source"
		)
			throw inUse(name);

	const settings = (output: Output) => ({
		url: `${overlayUrl}/${output}`,
		width,
		height,
	});
	for (const output of outputs)
		if (haveInputs.has(inputName(output)))
			await request("SetInputSettings", {
				inputName: inputName(output),
				inputSettings: settings(output),
				overlay: true,
			});

	// OBS puts each new scene directly below the current one, so the last one made
	// is the first in the list.
	const missing = [cameraScene, ...scenes.map((s) => s.name)].filter(
		(name) => !haveScenes.has(name),
	);
	for (const sceneName of missing.toReversed())
		await request("CreateScene", { sceneName });

	for (const { name: sceneName, camera, overlays, hidden = [] } of scenes) {
		const { sceneItems } = await request<{
			sceneItems: { sourceName: string }[];
		}>("GetSceneItemList", { sceneName });
		const present = new Set(sceneItems.map((i) => i.sourceName));

		if (camera && !present.has(cameraScene)) {
			const { sceneItemId } = await request<{ sceneItemId: number }>(
				"CreateSceneItem",
				{ sceneName, sourceName: cameraScene },
			);
			// A new item goes to the front, and the camera belongs at the back.
			await request("SetSceneItemIndex", {
				sceneName,
				sceneItemId,
				sceneItemIndex: 0,
			});
		}
		for (const output of [...overlays, ...hidden]) {
			const name = inputName(output);
			if (present.has(name)) continue;
			const sceneItemEnabled = overlays.includes(output);
			let sceneItemId: number;
			if (haveInputs.has(name)) {
				({ sceneItemId } = await request<{ sceneItemId: number }>(
					"CreateSceneItem",
					{ sceneName, sourceName: name, sceneItemEnabled },
				));
			} else {
				({ sceneItemId } = await request<{ sceneItemId: number }>(
					"CreateInput",
					{
						sceneName,
						inputName: name,
						inputKind: "browser_source",
						inputSettings: settings(output),
						sceneItemEnabled,
					},
				));
				haveInputs.set(name, "browser_source");
			}
			await request("SetSceneItemTransform", {
				sceneName,
				sceneItemId,
				sceneItemTransform: {
					positionX: (baseWidth - width) / 2,
					positionY: (baseHeight - height) / 2,
				},
			});
		}
	}
	return { added: missing.length };
}

const inUse = (name: string) =>
	new Error(
		`OBS already has something else with the name "${name}". Rename it in OBS and try again`,
	);
