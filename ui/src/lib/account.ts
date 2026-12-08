// Deleting the account: the typed confirmation and the request.

import { post } from './api';
import { DELETE_PHRASE, type DeleteAccountRequest } from './types';

/** Whether the typed text is the phrase (any case, spaces around it; š must be š). */
export function confirmsDeletion(input: string): boolean {
	return input.trim().toLocaleLowerCase('sr') === DELETE_PHRASE;
}

/** Deletes the account for good; every session ends with it. */
export const deleteAccount = (req: DeleteAccountRequest) => post<void>('/me/delete', req);

/**
 * Set while the app leaves for the sign-in page after the account was
 * deleted, so the layout doesn't send the signed-out page there itself
 * (without the notice).
 */
export const farewell = { leaving: false };
