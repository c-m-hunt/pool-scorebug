import react from "@vitejs/plugin-react";
import { defineConfig, type Plugin } from "vite";

const layerPath = /^\/o\/[^/]+\/[^/]+$/;
const appPath = /^\/(|login|join|account|users|b\/[^/]+)$/;

// In production the Go server maps page addresses to the two HTML files. This
// does the same for the dev server.
const pages: Plugin = {
	name: "pages",
	configureServer(server) {
		server.middlewares.use((req, _res, next) => {
			const [path, query] = (req.url ?? "").split("?");
			if (layerPath.test(path)) req.url = "/overlay.html";
			else if (appPath.test(path)) req.url = "/app.html";
			if (query && req.url?.endsWith(".html")) req.url += `?${query}`;
			next();
		});
	},
};

export default defineConfig({
	appType: "mpa",
	plugins: [react(), pages],
	build: {
		// The content security policy allows files from this origin only, so
		// nothing may be turned into a data: URL.
		assetsInlineLimit: 0,
		modulePreload: { polyfill: false },
		rollupOptions: { input: ["app.html", "overlay.html"] },
	},
	server: {
		port: 5173,
		strictPort: true,
		// The Host header is passed on unchanged. Run the server with
		// PUBLIC_URL=http://localhost:5173 so that it matches.
		proxy: { "/api": { target: "http://localhost:8080", ws: true } },
	},
});
