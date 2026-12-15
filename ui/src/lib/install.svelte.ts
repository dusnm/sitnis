// Installing the web app (see src/service-worker.ts and the manifest).
// Chrome and Edge offer installing through an event that fires once, soon
// after the page loads, so it's caught here at startup; Safari on iOS has
// no such event and installs from its Share menu.

/** The browser's install prompt (Chromium's BeforeInstallPromptEvent). */
interface InstallPrompt extends Event {
	prompt(): Promise<void>;
	userChoice: Promise<{ outcome: 'accepted' | 'dismissed' }>;
}

import { isDesktop } from '#lib/desktop.ts';

const browser = typeof window !== 'undefined';

export const install = $state({
	/** Inside the Sitniš desktop app (desktop/): nothing to install. */
	desktop: isDesktop,
	/** Running as an installed app. */
	installed: browser && matchMedia('(display-mode: standalone)').matches,
	/** The browser can install it with a button (Chromium). */
	available: false,
	/** Safari on an iPhone or iPad: installs from Share → Add to Home Screen. */
	// (iPads report themselves as a Mac with a touch screen.)
	ios: browser && (/iP(hone|ad|od)/.test(navigator.userAgent) || (navigator.maxTouchPoints > 1 && /Macintosh/.test(navigator.userAgent)))
});

let deferred: InstallPrompt | null = null;

if (browser) {
	addEventListener('beforeinstallprompt', (e) => {
		e.preventDefault();
		if (isDesktop) return;
		deferred = e as InstallPrompt;
		install.available = true;
	});

	addEventListener('appinstalled', () => {
		deferred = null;
		install.available = false;
		install.installed = true;
	});
}

/** Shows the browser's install dialog; true when the user installed. */
export async function promptInstall(): Promise<boolean> {
	if (!deferred) return false;
	const e = deferred;
	deferred = null;
	install.available = false;
	await e.prompt();

	return (await e.userChoice).outcome === 'accepted';
}
