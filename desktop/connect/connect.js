// The connect screen: choose a Sitniš server, or reach the saved one.
// Talks to the Rust side (src-tauri/src/lib.rs) through Tauri's commands.
'use strict';

const invoke = (cmd, args) => window.__TAURI__.core.invoke(cmd, args);
const $ = (id) => document.getElementById(id);
const panels = ['checking', 'unreachable', 'choose', 'insecure'];

function show(id, server) {
	for (const p of panels) $(p).hidden = p !== id;
	if (server) for (const el of document.querySelectorAll('[data-server]')) el.textContent = server;
}

function choose(address, error) {
	show('choose');
	const input = $('address');
	if (address !== undefined) input.value = address;
	setError(error || '');
	input.focus();
	input.select();
}

function setError(message) {
	$('address-error').textContent = message;
	$('address-error').hidden = !message;
	$('address').setAttribute('aria-invalid', message ? 'true' : 'false');
}

async function open() {
	try {
		await invoke('open_server');
	} catch (e) {
		choose(undefined, String(e));
	}
}

// At start, with a saved server: check it answers, then open it.
async function reach(server) {
	show('checking', server);
	try {
		await invoke('check_server');
		await open();
	} catch (e) {
		$('unreachable-why').textContent = String(e);
		show('unreachable', server);
		$('retry').focus();
	}
}

$('choose').addEventListener('submit', async (event) => {
	event.preventDefault();
	const button = $('submit');
	button.disabled = true;
	button.textContent = 'Povezujem se…';
	setError('');
	try {
		const c = await invoke('connect', { address: $('address').value });
		if (c.insecure) {
			show('insecure', c.server);
			$('insecure-ok').focus();
		} else {
			await open();
		}
	} catch (e) {
		setError(String(e));
		$('address').focus();
	} finally {
		button.disabled = false;
		button.textContent = 'Poveži se';
	}
});

$('retry').addEventListener('click', () => reach(document.querySelector('[data-server]').textContent));
$('open-anyway').addEventListener('click', open);
$('change').addEventListener('click', () => choose(document.querySelector('[data-server]').textContent));
$('insecure-ok').addEventListener('click', open);
$('insecure-back').addEventListener('click', () => choose());

$('forget').addEventListener('click', () => {
	$('forget').hidden = true;
	$('forget-confirm').hidden = false;
	$('forget-cancel').focus();
});
$('forget-cancel').addEventListener('click', () => {
	$('forget-confirm').hidden = true;
	$('forget').hidden = false;
	$('forget').focus();
});
$('forget-ok').addEventListener('click', () => invoke('forget_data'));

(async () => {
	invoke('app_info')
		.then((i) => ($('version').textContent = `Sitniš za računar ${i.version}`))
		.catch(() => {});

	const params = new URLSearchParams(location.search);
	if (params.has('previous')) return choose(params.get('previous'));

	const server = await invoke('saved_server').catch(() => null);
	if (server) reach(server);
	else choose('');
})();
