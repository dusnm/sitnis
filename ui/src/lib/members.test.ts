import { describe, expect, it } from 'vitest';
import { addedByNote, memberChoices, memberName, shared } from './members';
import type { Household } from './types';

const member = (user_id: string, display_name: string, you = false) => ({ user_id, display_name, joined_at: '', you });
const home: Household = {
	id: 'h',
	name: 'Kod kuće',
	personal: false,
	members: [member('s', 'Stefan'), member('m', 'Milica', true), member('a', 'Đorđe'), member('z', 'Ana')]
};

describe('members', () => {
	it('lists you first, then the others by name', () => {
		expect(memberChoices(home).map((c) => c.label)).toEqual(['Milica (vi)', 'Ana', 'Đorđe', 'Stefan']);
		expect(memberChoices(home)[0].id).toBe('m');
	});

	it('keeps a former member who still owns the expense', () => {
		expect(memberChoices(home, 'gone').at(-1)).toEqual({ id: 'gone', label: 'Bivši član' });
		expect(memberChoices(home, 's')).toHaveLength(4);
		expect(memberChoices(null)).toEqual([]);
	});

	it('knows whether there is anyone to add for', () => {
		expect(shared(home)).toBe(true);
		expect(shared({ ...home, members: [member('m', 'Milica', true)] })).toBe(false);
		expect(shared(null)).toBe(false);
	});

	it('names who entered an expense for someone else', () => {
		expect(addedByNote(home, { owner_id: 's', added_by: 'm' })).toBe('uneo/la Milica');
		expect(addedByNote(home, { owner_id: 's', added_by: 's' })).toBe('');
		expect(addedByNote(home, { owner_id: 's' })).toBe('');
		expect(memberName(home, 'x')).toBe('Bivši član');
	});
});
