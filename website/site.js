// sitnis.rs: the site's only script, loaded in <head> without defer so the
// saved light or dark is set before the page is drawn (no flash of the default).
//
// - Light, dark or the system's, from the header's menu, kept in
//   localStorage. Without this script the menu stays hidden and the site
//   follows the system.
// - The visitor's system, as data-os on <html> (windows, linux, mac or
//   other), so style.css shows the desktop app's download for it first.
//   Without this script every download is listed.
// - The browser's bar colour (theme-color) follows light or dark, and the
//   gallery starts on the phone shots on a phone.
(function () {
	'use strict';

	var KEY = 'sitnis-site';
	var MODES = ['system', 'light', 'dark'];
	var root = document.documentElement;

	function load() {
		try {
			var saved = JSON.parse(localStorage.getItem(KEY) || '{}');
			return { mode: MODES.indexOf(saved.mode) >= 0 ? saved.mode : 'system' };
		} catch (e) {
			return { mode: 'system' };
		}
	}

	function apply(p) {
		if (p.mode === 'system') root.removeAttribute('data-mode');
		else root.setAttribute('data-mode', p.mode);
	}

	function save(p) {
		try {
			localStorage.setItem(KEY, JSON.stringify(p));
		} catch (e) {
			// Private mode or storage off: the choice lasts for this page.
		}
	}

	// The visitor's system: the client hint where there is one (Chromium),
	// else the user agent. Phones count as "other": no desktop build fits.
	function os() {
		var platform = (navigator.userAgentData && navigator.userAgentData.platform) || '';
		var ua = navigator.userAgent || '';
		if (/android|iphone|ipad|ipod/i.test(ua) || (navigator.userAgentData && navigator.userAgentData.mobile)) return 'other';
		if (/windows/i.test(platform) || /windows/i.test(ua)) return 'windows';
		// iPadOS says it's a Mac; it has a touch screen, which Macs don't.
		if (/mac/i.test(platform) || /macintosh|mac os x/i.test(ua)) return navigator.maxTouchPoints > 1 ? 'other' : 'mac';
		if (/linux|chrome ?os/i.test(platform) || /linux|x11/i.test(ua)) return /cros/i.test(ua) ? 'other' : 'linux';
		return 'other';
	}

	var prefs = load();
	apply(prefs);
	root.classList.add('js');
	root.setAttribute('data-os', os());

	var en = /^en/i.test(root.lang);
	var T = en
		? { modes: 'Appearance', system: 'System', light: 'Light', dark: 'Dark' }
		: { modes: 'Izgled', system: 'Sistem', light: 'Svetla', dark: 'Tamna' };

	// Lucide icons (ISC), as elsewhere on the site.
	var ICONS = {
		system: '<rect width="20" height="14" x="2" y="3" rx="2"/><line x1="8" x2="16" y1="21" y2="21"/><line x1="12" x2="12" y1="17" y2="21"/>',
		light:
			'<circle cx="12" cy="12" r="4"/><path d="M12 2v2"/><path d="M12 20v2"/><path d="m4.93 4.93 1.41 1.41"/><path d="m17.66 17.66 1.41 1.41"/><path d="M2 12h2"/><path d="M20 12h2"/><path d="m6.34 17.66-1.41 1.41"/><path d="m19.07 4.93-1.41 1.41"/>',
		dark: '<path d="M20.985 12.486a9 9 0 1 1-9.473-9.472c.405-.022.617.46.402.803a6 6 0 0 0 8.268 8.268c.344-.215.825-.004.803.401"/>'
	};
	var icon = function (name) {
		return '<svg viewBox="0 0 24 24" aria-hidden="true">' + ICONS[name] + '</svg>';
	};

	function menu(slot) {
		var id = 'theme-' + Math.random().toString(36).slice(2, 8);
		// The button shows the current choice's icon.
		var html =
			'<button type="button" class="btn small theme-button" aria-expanded="false" aria-controls="' + id + '" aria-haspopup="true">' +
			'<span class="current">' + icon(prefs.mode) + '</span><span>' + T.modes + '</span></button>' +
			'<div class="theme-panel" id="' + id + '" hidden>';
		html += '<fieldset><legend class="visually-hidden">' + T.modes + '</legend><div class="mode-list">';
		MODES.forEach(function (m) {
			html +=
				'<label class="mode-option"><input type="radio" name="' + id + '-mode" value="' + m + '"' + (m === prefs.mode ? ' checked' : '') + ' />' +
				icon(m) + '<span>' + T[m] + '</span></label>';
		});
		html += '</div></fieldset></div>';
		slot.innerHTML = html;

		var button = slot.querySelector('.theme-button');
		var panel = slot.querySelector('.theme-panel');
		function toggle(open) {
			panel.hidden = !open;
			button.setAttribute('aria-expanded', String(open));
		}
		button.addEventListener('click', function () {
			toggle(panel.hidden);
		});
		document.addEventListener('click', function (e) {
			if (!panel.hidden && !slot.contains(e.target)) toggle(false);
		});
		slot.addEventListener('keydown', function (e) {
			if (e.key === 'Escape' && !panel.hidden) {
				toggle(false);
				button.focus();
			}
		});
		panel.addEventListener('change', function (e) {
			var input = e.target;
			prefs.mode = input.value;
			button.querySelector('.current').innerHTML = icon(prefs.mode);
			apply(prefs);
			save(prefs);
			paintBar();
		});
	}

	// The browser's bar (theme-color) in the page's background colour.
	function paintBar() {
		var bg = getComputedStyle(document.body).backgroundColor;
		var metas = document.querySelectorAll('meta[name="theme-color"]');
		for (var i = 0; i < metas.length; i++) {
			metas[i].removeAttribute('media');
			metas[i].setAttribute('content', bg);
		}
	}

	document.addEventListener('DOMContentLoaded', function () {
		var slots = document.querySelectorAll('[data-theme-menu]');
		for (var i = 0; i < slots.length; i++) menu(slots[i]);
		paintBar();
		if (window.matchMedia) matchMedia('(prefers-color-scheme: dark)').addEventListener('change', paintBar);
		var phone = document.querySelector('.switch input[value="phone"]');
		if (phone && window.matchMedia && matchMedia('(max-width: 600px)').matches) phone.checked = true;
	});
})();
