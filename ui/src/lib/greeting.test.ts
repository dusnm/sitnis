import { describe, expect, it } from 'vitest';
import { greeting } from './greeting';

const at = (h: number, m = 0) => new Date(2026, 11, 2, h, m);

describe('greeting', () => {
	it('follows the time of day', () => {
		expect(greeting(at(5))).toEqual({ text: 'Dobro jutro', time: 'morning' });
		expect(greeting(at(11, 59)).text).toBe('Dobro jutro');
		expect(greeting(at(12))).toEqual({ text: 'Dobar dan', time: 'day' });
		expect(greeting(at(17, 59)).text).toBe('Dobar dan');
		expect(greeting(at(18))).toEqual({ text: 'Dobro veče', time: 'evening' });
		expect(greeting(at(0)).text).toBe('Dobro veče');
		expect(greeting(at(4, 59)).text).toBe('Dobro veče');
	});
});
