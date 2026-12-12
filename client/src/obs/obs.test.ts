import { expect, test } from "vitest";
import { layers } from "../types";
import { answer, type Request } from "./client";
import { cameraScene, inputName, scenes, setUpScenes } from "./setup";

/** Enough of OBS to hold scenes, sources and their order. */
function fakeObs(width = 1920, height = 1080) {
	type Item = { sourceName: string; sceneItemId: number; on: boolean };
	const all = new Map<string, Item[]>([["My scene", []]]);
	const inputs = new Map<string, { kind: string; url?: string }>();
	const order = ["My scene"];
	let id = 0;
	const add = (d: Record<string, unknown>, sourceName: string) => {
		const sceneItemId = ++id;
		all.get(d.sceneName as string)?.push({
			sourceName,
			sceneItemId,
			on: d.sceneItemEnabled !== false,
		});
		return { sceneItemId };
	};
	const writes: string[] = [];
	const request = (async (type: string, d: Record<string, unknown> = {}) => {
		if (!type.startsWith("Get")) writes.push(type);
		const settings = d.inputSettings as { url: string };
		switch (type) {
			case "GetInputKindList":
				return { inputKinds: ["browser_source"] };
			case "GetVideoSettings":
				return { baseWidth: width, baseHeight: height };
			case "GetSceneList":
				return { scenes: [...all.keys()].map((sceneName) => ({ sceneName })) };
			case "GetInputList":
				return {
					inputs: [...inputs].map(([name, { kind }]) => ({
						inputName: name,
						unversionedInputKind: kind,
					})),
				};
			case "GetSceneItemList":
				return { sceneItems: all.get(d.sceneName as string) };
			case "CreateScene":
				// Directly below the current scene, as OBS does it.
				order.splice(1, 0, d.sceneName as string);
				all.set(d.sceneName as string, []);
				return {};
			case "CreateInput":
				inputs.set(d.inputName as string, {
					kind: d.inputKind as string,
					url: settings.url,
				});
				return add(d, d.inputName as string);
			case "SetInputSettings":
				inputs.set(d.inputName as string, {
					kind: "browser_source",
					url: settings.url,
				});
				return {};
			case "CreateSceneItem":
				return add(d, d.sourceName as string);
			case "SetSceneItemIndex": {
				const items = all.get(d.sceneName as string) ?? [];
				const from = items.findIndex((i) => i.sceneItemId === d.sceneItemId);
				items.splice(d.sceneItemIndex as number, 0, ...items.splice(from, 1));
				return {};
			}
			case "SetSceneItemTransform":
				return {};
		}
		throw new Error(type);
	}) as Request;
	return { request, all, order, inputs, writes };
}

test("makes every scene and points every overlay to the board", async () => {
	const obs = fakeObs();
	const { added } = await setUpScenes(obs.request, "https://x/o/one");
	expect(added).toBe(scenes.length + 1);
	expect(obs.order).toEqual([
		"My scene",
		cameraScene,
		...scenes.map((s) => s.name),
	]);
	for (const output of ["program", ...layers] as const)
		expect(obs.inputs.get(inputName(output))?.url).toBe(
			`https://x/o/one/${output}`,
		);
	expect(obs.all.get("Pool: Match")?.map((i) => [i.sourceName, i.on])).toEqual([
		[cameraScene, true],
		[inputName("scorebug"), true],
		[inputName("race"), false],
		[inputName("clock"), false],
		[inputName("lowerthird"), false],
	]);
});

test("a second run changes only the links", async () => {
	const obs = fakeObs();
	await setUpScenes(obs.request, "https://x/o/one");
	obs.writes.length = 0;
	expect(await setUpScenes(obs.request, "https://x/o/two")).toEqual({
		added: 0,
	});
	expect(new Set(obs.writes)).toEqual(new Set(["SetInputSettings"]));
	for (const { url } of obs.inputs.values())
		expect(url).toMatch(/^https:\/\/x\/o\/two\//);
});

test("puts back a removed camera behind the overlays", async () => {
	const obs = fakeObs();
	await setUpScenes(obs.request, "https://x/o/one");
	obs.all.get("Pool: Match")?.shift();
	await setUpScenes(obs.request, "https://x/o/one");
	expect(obs.all.get("Pool: Match")?.[0].sourceName).toBe(cameraScene);
});

test("stops before any change if a name is in use", async () => {
	const obs = fakeObs();
	obs.inputs.set(inputName("ticker"), { kind: "image_source" });
	await expect(setUpScenes(obs.request, "https://x/o/one")).rejects.toThrow(
		"Pool overlay: ticker",
	);
	expect(obs.writes).toEqual([]);
});

test("answers the OBS password challenge", async () => {
	// The example in the obs-websocket protocol document.
	expect(
		await answer("supersecretpassword", {
			challenge: "+IxH4CnCiqpX1rM9scsNynZzbOe4KhDeYcTNS3PDaeY=",
			salt: "lM1GncleQOaCu9lT1yeUZhFYnqhsLLP1G5lAGo3ixaI=",
		}),
	).toBe("1Ct943GAT+6YQUUX47Ia/ncufilbe6+oD6lY+5kaCu4=");
});
