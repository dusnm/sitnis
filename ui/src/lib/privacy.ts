// The privacy notice's details from the server (GET /api/v1/privacy): who
// runs this instance and how long it keeps what. No sign-in needed.

import { get } from './api';

/** Who runs the instance: the controller of its users' data. Each field may be missing. */
export interface PrivacyOperator {
	name?: string;
	/** An email address or a postal address. */
	contact?: string;
	country?: string;
}

/** How long the server keeps data that outlives its use, in days. */
export interface PrivacyRetention {
	session_days: number;
	sent_mail_days: number;
	export_days: number;
	/** The access logs' default rotation, in English (e.g. "Docker json-file: 5 files of up to 10 MB …"). */
	log_rotation: string;
}

export interface Privacy {
	/** Missing when the operator hasn't named themselves. */
	operator?: PrivacyOperator;
	retention: PrivacyRetention;
}

export const loadPrivacy = () => get<Privacy>('/privacy', { anonymous: true }).then((r) => r.data);

/** Whether a contact is an email address (to link with mailto:). */
export const isEmail = (s: string) => /^[^\s@<>]+@[^\s@<>]+\.[^\s@<>]+$/.test(s);
