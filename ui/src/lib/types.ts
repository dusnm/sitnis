// API shapes (see docs/api/swagger.yaml). Amounts are integers in minor
// units of the currency (para for RSD); quantities in thousandths.

export interface Session {
	token: string;
	token_expires_at: string;
	session_id: string;
	session_expires_at: string;
	totp_required: boolean;
}

export type CategorySource = 'user' | 'learned' | 'price_list' | 'shop';

export interface Item {
	id: string;
	category_id?: string;
	category_name?: string;
	category_source?: CategorySource;
	name: string;
	quantity_milli: number;
	total: number;
	/** How much of the line people outside the household had (thousandths), and its part of total; absent when none. Only total - outside_total counts as spending. */
	outside_quantity_milli?: number;
	outside_total?: number;
	/** Of a bill split by items: who had the line, the owner first (value 1 for one member or a share, else pieces in thousandths; amount their part of the household's part, the owner's what the others' leave). */
	split?: SplitPart[];
	gtin?: string;
}

export interface Expense {
	id: string;
	/** Whose it is: a household member, who may have had another add it. */
	owner_id: string;
	/** Who entered it; absent once they deleted their account. */
	added_by?: string;
	invoice_number?: string;
	issued_at: string;
	/** The whole bill, as printed. */
	total: number;
	/** What people outside the household had of it and paid back: not the household's spending (total - outside). Absent when none. */
	outside?: number;
	currency: string;
	tax_id?: string;
	merchant: string;
	location?: string;
	url?: string;
	items: Item[];
	/** A fiscal receipt's invoice type from its QR code: 0 normal, 4 advance. Absent when unknown. */
	invoice_type?: number;
	/** How a fiscal receipt was paid, as the portal reports it; absent when unknown. */
	payment_methods?: PaymentMethod[];
	// A receipt without items may count whole toward a category group.
	category_group_id?: string;
	// In a list filtered by item name or category: the sum of the items
	// that match.
	matched_total?: number;
	/** How the bill is divided among household members; absent when it isn't. */
	split?: Split;
	/** In a list filtered by member: their part of the bill (total unless split). */
	portion?: number;
	/** How it is paid over time; absent when it was paid at once. */
	plan?: Plan;
	/** The subscription that charged it; absent for any other expense. */
	subscription_id?: string;
	/** Your bookmark on it, to find it again; absent when you have none. Each member's are their own. */
	bookmark?: Bookmark;
	/** The shop's picture: a subscription charge's subscription icon, or the logo of a shop whose price list is public; absent otherwise. */
	logo?: ShopLogo;
}

/** A shop's picture: a price list shop's logo (GET /shop-logos/{id}) or a subscription's icon (GET /subscriptions/{id}/icon), at version. */
export interface ShopLogo {
	kind: 'shop' | 'subscription';
	id: string;
	version: string;
}

/** A member's bookmark on an expense. */
export interface Bookmark {
	created_at: string;
}

export type PaymentMethod = 'card' | 'cheque' | 'cash' | 'instant' | 'transfer' | 'voucher' | 'other';

export type PlanMethod = 'card' | 'cheques' | 'deferred' | 'other';

/** An expense paid in installments; spending counts when each falls due, the fee included. */
export interface Plan {
	method: PlanMethod;
	/** On top of the total, spread over the installments equally. */
	fee: number;
	bank?: string;
	/** In date order, numbered from 1. */
	installments: Installment[];
	/** Installments whose date has passed (Belgrade) and that aren't marked uncashed. */
	paid_count: number;
	/** What's left to pay, fees included. */
	remaining: number;
	/** A cheque plan in dinars with a cheque above 5.000 RSD: only a warning. */
	over_cheque_limit: boolean;
}

export interface Installment {
	n: number;
	/** "2027-01-15". */
	due_on: string;
	/** 1 for equal parts, minor units for an amount typed for it. */
	value: number;
	amount: number;
	fee: number;
	cheque_number?: string;
	/** A cheque not cashed yet: it stays open after its date. */
	uncashed: boolean;
	paid: boolean;
}

/** An open installment (GET /obligations): due today or later, or a cheque not cashed yet. */
export interface Obligation {
	expense_id: string;
	owner_id: string;
	merchant: string;
	currency: string;
	method: PlanMethod;
	bank?: string;
	/** n of count. */
	n: number;
	count: number;
	due_on: string;
	cheque_number?: string;
	uncashed: boolean;
	/** The installment's, or with owner_id that member's part. */
	amount: number;
	fee: number;
	/** When the plan's last installment falls due. */
	last_due_on: string;
}

export interface ObligationSum {
	currency: string;
	remaining: number;
	/** Due this month in Belgrade, uncashed cheques and subscription charges included. */
	this_month: number;
	/** What the active subscriptions cost a month. */
	subscriptions_monthly: number;
}

export interface Obligations {
	/** Soonest first. */
	installments: Obligation[];
	/** Active ones by the next charge, then the cancelled ones. */
	subscriptions: Subscription[];
	/** By currency, the largest first. */
	sums: ObligationSum[];
}

/** 'items': by the bill's lines, each line's parts in Item.split. */
export type SplitMode = 'equal' | 'percent' | 'amounts' | 'items';

/** A bill divided among household members; each part counts as that
 * member's spending. The owner's part is what the others' leave. */
export interface Split {
	mode: SplitMode;
	/** The owner first. */
	parts: SplitPart[];
}

export interface SplitPart {
	user_id: string;
	/** What was chosen: 1 for equal, basis points for percent, minor units for amounts. */
	value: number;
	/** The member's part, in minor units of the bill's currency. */
	amount: number;
}

// A listed item; a receipt without items is listed as one row with
// missing_items, no id or name, the receipt's total and its group.
export interface ItemDetails extends Item {
	missing_items?: boolean;
	category_group_id?: string;
	category_group_name?: string;
	expense_id: string;
	owner_id: string;
	added_by?: string;
	currency: string;
	issued_at: string;
	invoice_number?: string;
	merchant: { name: string; tax_id?: string; location?: string };
	/** In a list filtered by member: their part of the line. */
	portion?: number;
}

export interface Category {
	id: string;
	name: string;
	/** The taxonomy code of a default category; absent for the household's own. */
	code?: number;
	/** How many of the household's items are in it. */
	items?: number;
	/** The category group it counts toward in statistics. */
	group_id?: string;
}

/** A category group, which statistics sum categories by. */
export interface CategoryGroup {
	id: string;
	name: string;
	/** The default group it stands for (1-13; 13 is Ostalo, which can't be deleted); absent for the household's own. */
	code?: number;
}

export interface Member {
	user_id: string;
	display_name: string;
	joined_at: string;
	you: boolean;
	/** Changes with each new photo; absent without one. */
	photo_version?: string;
}

export interface Profile {
	id: string;
	email: string;
	display_name: string;
	/** What amounts are shown in; others are converted at the NBS middle rate. */
	currency: string;
	/** Whose expenses the monthly report covers. */
	report_scope: ReportScope;
	/** The currency the header's switch flips amounts to; absent for none. */
	secondary_currency?: string;
	photo_version?: string;
	totp_enabled: boolean;
	invites: { limit: number; left: number };
	/** Whether the address was confirmed by a mailed link. */
	email_verified: boolean;
	/** Which notification emails the user gets. */
	email_notifications: EmailNotifications;
	/** Which notifications reach the in-app inbox (and the user's devices). */
	app_notifications: AppNotifications;
}

/** In-app notifications, each on or off (a ready data export is always announced). */
export interface AppNotifications {
	monthly_report: boolean;
	expense_assigned: boolean;
	cheque_due: boolean;
}

/** Notification emails, each on or off (mail the account needs is always sent). */
export interface EmailNotifications {
	monthly_report: boolean;
	security: boolean;
	household: boolean;
}

/** GET /me: who is signed in, and whether they must confirm their address first. */
export interface Me {
	id: string;
	email_verified: boolean;
	/** The server sends email, so an unconfirmed address blocks the app. */
	email_required: boolean;
	/** The user administers the instance: the Administracija page (/admin). */
	is_admin: boolean;
}

/** GET /auth/options: what the server offers before sign-in. */
export interface AuthOptions {
	/** The server sends email (password recovery, confirmations). */
	email: boolean;
}

export interface RegistrationInvite {
	id: string;
	status: 'unused' | 'used' | 'revoked';
	created_at: string;
	used_by?: string;
	used_at?: string;
}

export interface InviteList {
	invites: RegistrationInvite[];
	limit: number;
	left: number;
}

export interface CreatedInvite {
	id: string;
	code: string;
	path: string;
	created_at: string;
	left: number;
}

export interface TOTPSetup {
	algorithm: 'SHA1' | 'SHA256';
	secret: string;
	otpauth_uri: string;
	/** Shown to the user when present (e.g. app support for SHA-256). */
	warning?: string;
}

export interface Household {
	id: string;
	name: string;
	personal: boolean;
	members: Member[];
}

export interface Invite {
	code: string;
	expires_at: string;
}

export interface PageMeta {
	total: number;
	limit: number;
	offset: number;
	/** On Računi and Stavke: every match's sum by currency, largest first. */
	sums?: Sum[];
}

/** The sum of a list's matches in one currency, over every page. */
export interface Sum {
	currency: string;
	count: number;
	total: number;
	/** Računi filtered by items: the sum of the matching items. */
	matched_total?: number;
	/** A list filtered by member: the sum of their parts. */
	portion?: number;
	/**
	 * These sums converted by the server to the currencies the user may
	 * show amounts in, each row at the NBS rate of its expense's day; one
	 * is missing when some day had no rate for it.
	 */
	in?: { currency: string; total: number; matched_total?: number; portion?: number }[];
}

export interface ClientInfo {
	app?: string;
	app_version?: string;
	browser?: string;
	browser_version?: string;
	os?: string;
	os_version?: string;
	/** computer, phone, tablet, tv, wearable or console. */
	device?: string;
	device_model?: string;
}

export interface SessionInfo {
	id: string;
	user_agent: string;
	client: ClientInfo;
	/** One line, e.g. "Firefox 133 on Linux". */
	label: string;
	ip?: string;
	expires_at: string;
	current: boolean;
}

export interface StatsRange {
	from: string;
	to: string;
}

/** One of the period's most expensive item lines; total is converted, original_total in currency. */
export interface StatsItem {
	id: string;
	expense_id: string;
	name: string;
	merchant: string;
	issued_at: string;
	quantity_milli: number;
	total: number;
	original_total: number;
	currency: string;
}

export interface Stats {
	period: StatsRange;
	previous: StatsRange;
	bucket: 'day' | 'week' | 'month';
	/** When spending counted: installments when paid, or all of it when bought (absent from an older server). */
	basis?: 'paid' | 'bought';
	currency: string;
	/** The currency asked for, when the report is in RSD because it had no rate. */
	requested_currency?: string;
	/**
	 * The NBS lists conversions used, each amount at its own day's: the
	 * newest (its rates in used), and first_list_date the oldest when more
	 * than one was.
	 */
	rates?: {
		list_date: string;
		nbs_no: number;
		first_list_date?: string;
		used: { currency: string; unit: number; middle: string }[];
	};
	total: number;
	previous_total: number;
	count: number;
	/** whole_bill lines are a group's (group_id) receipts without items; the fees line is payment plans' fees. */
	by_category: {
		category_id?: string;
		group_id?: string;
		whole_bill?: boolean;
		fees?: boolean;
		name?: string;
		total: number;
		previous_total: number;
	}[];
	/** by_category summed by the categories' groups (absent from an older server); fees as in by_category. */
	by_group?: { group_id?: string; fees?: boolean; name?: string; total: number; previous_total: number }[];
	over_time: { start: string; total: number }[];
	top_merchants: { name: string; tax_id?: string; total: number; count: number }[];
	top_items?: StatsItem[];
	by_member?: { user_id: string; total: number }[];
	by_currency: { currency: string; original_total: number; converted_total: number; count: number }[];
	unconverted?: { currency: string; original_total: number; count: number }[];
}

export type ReportScope = 'household' | 'own';

/** A month's PDF report; the file is at /monthly-reports/{id}/pdf. */
export interface MonthlyReport {
	id: string;
	/** The month's first day, YYYY-MM-DD. */
	month: string;
	scope?: ReportScope;
	size?: number;
	created_at?: string;
}

/** An inbox entry; the app words it from its kind. */
export interface Notification {
	id: string;
	/** expense_assigned: actor added expense for you, or gave it to you.
	 * expense_split: actor split expense with you (portion is your part).
	 * data_export: a copy of your data (export) is ready to download.
	 * app_updated: the server was updated to app_version.
	 * cheque_due: cheque (of expense's plan) can be cashed tomorrow. An
	 * older app may get kinds it doesn't know yet. */
	kind: 'monthly_report' | 'expense_assigned' | 'data_export' | 'expense_split' | 'app_updated' | 'cheque_due';
	created_at: string;
	read_at?: string;
	report?: MonthlyReport;
	expense?: { id: string; merchant: string; total: number; currency: string; portion?: number };
	/** Absent once they deleted their account. */
	actor?: { id: string; display_name: string };
	/** The export a data_export is about. */
	export?: { id: string; expires_at?: string };
	/** The release an app_updated announces, e.g. "1.1.0". */
	app_version?: string;
	/** The cheque a cheque_due is about: n of count, due_on (YYYY-MM-DD) and
	 * amount with its part of the fee; absent once its plan changed. */
	cheque?: { n: number; count: number; due_on: string; amount: number };
}

/** A requested copy of the user's personal data (GET/POST /me/exports);
 * once ready its ZIP is at /me/exports/{id}/zip until expires_at. */
export interface DataExport {
	id: string;
	status: 'pending' | 'ready' | 'failed';
	requested_at: string;
	ready_at?: string;
	expires_at?: string;
	size?: number;
}

/** POST /me/delete: confirm is the phrase DELETE_PHRASE; code is needed
 * when two-factor is on; give_to hands the user's expenses to a member. */
export interface DeleteAccountRequest {
	password: string;
	code?: string;
	give_to?: string;
	confirm: string;
}

/** What a user types to confirm deleting their account. */
export const DELETE_PHRASE = 'obriši moj nalog';

export interface PushStatus {
	enabled: boolean;
	public_key?: string;
	subscribed: boolean;
}

export type SubscriptionPeriod = 'weekly' | 'monthly' | 'months' | 'yearly';

/** A recurring payment: every period it becomes an expense of its owner, until it is cancelled. */
export interface Subscription {
	id: string;
	owner_id: string;
	added_by?: string;
	/** The service, and its charges' merchant. */
	name: string;
	/** One charge, in minor units. */
	amount: number;
	currency: string;
	period: SubscriptionPeriod;
	/** N for period "months" (2 to 24). */
	months?: number;
	/** The next charge, "2027-01-15"; a cancelled one's would-be next. */
	next_due_on: string;
	/** What it costs a month, in minor units. */
	monthly_amount: number;
	cancelled_at?: string;
	website?: string;
	/** Absent without a website. */
	icon_status?: 'pending' | 'ready' | 'failed';
	/** When the icon is ready: ask for it with ?v= this. */
	icon_version?: string;
	created_at: string;
}
