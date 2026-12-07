import { describe, expect, it } from 'vitest';
import { ask, dialog } from './dialog.svelte.ts';

describe('ask', () => {
	it('resolves with the answer and closes', async () => {
		const answer = ask({ title: 'Obrisati?', confirm: 'Obriši', danger: true });
		expect(dialog.current?.title).toBe('Obrisati?');
		dialog.current?.resolve(true);
		expect(await answer).toBe(true);
		expect(dialog.current).toBeNull();
	});

	it('cancels a question still open when another is asked', async () => {
		const first = ask({ title: 'Prvo?', confirm: 'Da' });
		const second = ask({ title: 'Drugo?', confirm: 'Da' });
		expect(await first).toBe(false);
		expect(dialog.current?.title).toBe('Drugo?');
		dialog.current?.resolve(false);
		expect(await second).toBe(false);
	});
});
