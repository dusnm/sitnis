import { afterEach, describe, expect, it, vi } from 'vitest';

afterEach(() => {
	vi.unstubAllGlobals();
	vi.resetModules();
});

describe('desktop', () => {
	it('finds the app version in the user agent', async () => {
		const { desktopVersionIn } = await import('./desktop');
		const base = 'Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/605.1.15 (KHTML, like Gecko)';
		expect(desktopVersionIn(`${base} SitnisDesktop/0.1.0`)).toBe('0.1.0');
		expect(desktopVersionIn(`${base} SitnisDesktop/1.2.3-beta.1 Safari/605.1.15`)).toBe('1.2.3-beta.1');
		expect(desktopVersionIn(base)).toBeNull();
		expect(desktopVersionIn('')).toBeNull();
	});

	it('is a browser without the app', async () => {
		vi.stubGlobal('navigator', { userAgent: 'Mozilla/5.0 Firefox/140.0' });
		const d = await import('./desktop');
		expect(d.isDesktop).toBe(false);
		expect(d.desktopVersion()).toBeNull();
		expect(d.canInvoke()).toBe(false);
		expect(await d.desktopInvoke('app_info')).toBeNull();
		expect(await d.appInfo()).toBeNull();
	});

	it('knows the app by its user agent, also without IPC', async () => {
		vi.stubGlobal('navigator', { userAgent: 'Mozilla/5.0 SitnisDesktop/0.2.0' });
		vi.stubGlobal('window', {});
		const d = await import('./desktop');
		expect(d.isDesktop).toBe(true);
		expect(d.desktopVersion()).toBe('0.2.0');
		expect(d.canInvoke()).toBe(false);
		expect(await d.desktopInvoke('forget_server')).toBeNull();
	});

	it('calls the app through Tauri', async () => {
		const invoke = vi.fn(async (cmd: string) => (cmd === 'app_info' ? { version: '0.2.0', platform: 'linux' } : undefined));
		vi.stubGlobal('navigator', { userAgent: 'Mozilla/5.0 SitnisDesktop/0.2.0' });
		vi.stubGlobal('window', { __TAURI_INTERNALS__: { invoke } });
		const d = await import('./desktop');
		expect(d.canInvoke()).toBe(true);
		expect(await d.appInfo()).toEqual({ version: '0.2.0', platform: 'linux' });
		await d.forgetServer();
		expect(invoke).toHaveBeenLastCalledWith('forget_server', undefined);
		expect(await d.desktopInvoke('x', { a: 1 })).toBeUndefined();
		expect(invoke).toHaveBeenLastCalledWith('x', { a: 1 });
	});

	it('notifies only through an app that says it can', async () => {
		const invoke = vi.fn(async (cmd: string) => {
			if (cmd === 'app_info') return { version: '1.4.0', platform: 'linux', features: ['notifications'] };
			if (cmd === 'show_notification') return true;
		});
		vi.stubGlobal('navigator', { userAgent: 'Mozilla/5.0 SitnisDesktop/1.4.0' });
		vi.stubGlobal('window', { __TAURI_INTERNALS__: { invoke } });
		const d = await import('./desktop');
		expect(await d.canNotify()).toBe(true);
		expect(await d.showNotification({ title: 'Vaši podaci su spremni', url: '/files#podaci' })).toBe(true);
		expect(invoke).toHaveBeenLastCalledWith('show_notification', {
			title: 'Vaši podaci su spremni',
			body: undefined,
			url: '/files#podaci'
		});
	});

	it('tells the tray the unread count and the switch', async () => {
		const invoke = vi.fn(async (cmd: string) =>
			cmd === 'app_info' ? { version: '1.4.0', platform: 'linux', features: ['notifications', 'tray'] } : undefined
		);
		vi.stubGlobal('navigator', { userAgent: 'Mozilla/5.0 SitnisDesktop/1.4.0' });
		vi.stubGlobal('window', { __TAURI_INTERNALS__: { invoke } });
		const d = await import('./desktop');
		expect(await d.appFeatures()).toEqual(['notifications', 'tray']);
		await d.updateTray(3.7, true);
		expect(invoke).toHaveBeenLastCalledWith('update_tray', { unread: 3, notifications: true });
		await d.updateTray(-1, null);
		expect(invoke).toHaveBeenLastCalledWith('update_tray', { unread: 0, notifications: null });
	});

	it('does not notify through an older app', async () => {
		const invoke = vi.fn(async (cmd: string) => {
			if (cmd === 'app_info') return { version: '1.3.1', platform: 'linux' };
			throw new Error('show_notification not allowed');
		});
		vi.stubGlobal('window', { __TAURI_INTERNALS__: { invoke } });
		const d = await import('./desktop');
		expect(await d.canNotify()).toBe(false);
		expect(await d.showNotification({ title: 'x' })).toBe(false);
	});

	it('hands a page over to the app as a sitnis:// link', async () => {
		const { appLink, isDesktopClient } = await import('./desktop');
		expect(appLink(new URL('https://sitnis.example.com/register?invite=ab12#kod'))).toBe(
			'sitnis://sitnis.example.com/register?invite=ab12#kod'
		);
		expect(appLink(new URL('http://localhost:18095/inbox'))).toBe('sitnis://localhost:18095/inbox');
		expect(isDesktopClient({ app: 'Sitnis', device: 'computer' })).toBe(true);
		expect(isDesktopClient({ app: 'Sitnis', device: 'phone' })).toBe(false);
		expect(isDesktopClient({ device: 'computer' })).toBe(false);
	});

	it('knows a computer from a phone', async () => {
		vi.stubGlobal('navigator', { userAgent: 'Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0' });
		expect((await import('./desktop')).onComputer).toBe(true);
		vi.resetModules();
		vi.stubGlobal('navigator', { userAgent: 'Mozilla/5.0 (Linux; Android 10; K) Chrome/131.0.0.0 Mobile Safari/537.36' });
		expect((await import('./desktop')).onComputer).toBe(false);
		vi.resetModules();
		vi.stubGlobal('navigator', { userAgent: 'Mozilla/5.0 (X11; Linux x86_64) SitnisDesktop/1.4.0' });
		expect((await import('./desktop')).onComputer).toBe(false);
	});

	it('gives no app info when the command fails', async () => {
		vi.stubGlobal('window', { __TAURI_INTERNALS__: { invoke: () => Promise.reject(new Error('not allowed')) } });
		const d = await import('./desktop');
		expect(await d.appInfo()).toBeNull();
		await expect(d.forgetServer()).rejects.toThrow('not allowed');
	});
});
