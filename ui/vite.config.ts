import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vitest/config';

// The release being built (SITNIS_VERSION=v1.1.0, set by the image build),
// as the app's version: open apps poll /_app/version.json and update when
// it changes. Development builds get a unique one.
const release = /^v?(\d+\.\d+\.\d+)$/.exec(process.env.SITNIS_VERSION ?? '')?.[1];
const version = release ?? `dev-${Date.now()}`;

// The UI is a static single-page app: no server rendering, built to plain
// files in build/ that the Go app serves (the Docker image carries them,
// APP_UI_DIR). In development the Go
// app proxies / to this dev server (APP_UI_DEV_URL=http://localhost:5173),
// so pages, the API and cookies share one origin.
export default defineConfig({
	plugins: [
		sveltekit({
			adapter: adapter({ pages: 'build', assets: 'build', fallback: 'index.html', strict: true }),
			version: { name: version }
		})
	],
	resolve: {
		alias: {
			// tldts's prebuilt bundle: built from its ES modules, the
			// minifier copies the Public Suffix List's text into each place
			// that reads it (three times, ~120 KB gzipped against ~50).
			tldts: 'tldts/dist/index.esm.min.js'
		}
	},
	server: {
		port: 5173,
		strictPort: true,
		// No hmr settings: the reload websocket goes to the page's own
		// origin, the Go app, which proxies it here. Same-origin also works
		// from a phone on the local network, where browsers block plain-http
		// pages from connecting to another private address (Local Network
		// Access), so Vite itself never needs to leave localhost.
	},
	test: {
		include: ['src/**/*.test.ts'],
		environment: 'node'
	}
});
