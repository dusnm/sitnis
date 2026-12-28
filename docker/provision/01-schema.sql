-- sitnis schema. The postgres image runs provision/ scripts in name order,
-- once, when the data volume is empty (reset: docker compose ... down -v).
--
-- The shape follows a Serbian fiscal receipt: one expense per receipt,
-- with its items. An expense entered by hand is a receipt without an
-- invoice number. IDs are UUIDv7 (clients generate them offline; uuidv7()
-- is a fallback). Amounts are bigint minor units of the expense's
-- currency (para for RSD: 1 RSD = 100 para).
--
-- Clients sync through PowerSync, which reads inserts, updates and
-- deletes from logical replication, so no updated_at or tombstone columns
-- are needed.

BEGIN;

CREATE TABLE users (
    id            uuid PRIMARY KEY DEFAULT uuidv7(),
    email         text NOT NULL,
    display_name  text NOT NULL CHECK (length(btrim(display_name)) BETWEEN 1 AND 100),
    -- Key of the profile photo in file storage (see pkg/storage); NULL
    -- when the user has no photo.
    photo_key     text CHECK (photo_key <> ''),
    -- The currency amounts are shown in (stats, lists); others are
    -- converted at the NBS middle rate. RSD, EUR, USD, CHF or GBP
    -- (models.ReportCurrencies).
    currency      char(3) NOT NULL DEFAULT 'RSD' CHECK (currency ~ '^[A-Z]{3}$'),
    -- A second currency the app can switch every amount to (the header's
    -- switch), e.g. EUR for a user who shows dinars; NULL for none. Never
    -- the same as currency: setting currency to it clears it.
    secondary_currency char(3)
                  CHECK (secondary_currency ~ '^[A-Z]{3}$' AND secondary_currency <> currency),
    -- Whose expenses the monthly report covers: the whole household's,
    -- or only the user's own.
    report_scope  text NOT NULL DEFAULT 'household' CHECK (report_scope IN ('household', 'own')),
    -- When the user proved they read mail at email (a link sent to it);
    -- NULL until then. Only enforced while the server sends email
    -- (APP_SMTP_*): unverified users can then do nothing but verify.
    email_verified_at timestamptz,
    -- Which notification emails the user wants: the monthly report (PDF
    -- attached), security alerts (sign-in on a new device, password and
    -- two-factor changes), household changes (joined, removed). Mail the
    -- account needs (verification, password reset, address change) is
    -- always sent.
    email_reports   boolean NOT NULL DEFAULT false,
    email_security  boolean NOT NULL DEFAULT false,
    email_household boolean NOT NULL DEFAULT false,
    -- Which notifications land in the in-app inbox (and are pushed to the
    -- user's devices): the monthly report, and an expense another member
    -- added for the user or gave them. Off until the user turns them on.
    -- A copy of their data being ready is always announced.
    app_reports     boolean NOT NULL DEFAULT false,
    app_expenses    boolean NOT NULL DEFAULT false,
    -- The secret in every email's one-click unsubscribe link, which turns
    -- the three above off without signing in. Made the first time mail is
    -- sent to the user; kept in plain form, since each mail repeats it.
    email_unsubscribe_token text UNIQUE CHECK (email_unsubscribe_token <> ''),
    -- Whether the inbox (and the user's devices) gets a reminder the day
    -- before one of their cheques can be cashed ('cheque_due'). Off until
    -- the user turns it on, like app_expenses.
    app_cheques     boolean NOT NULL DEFAULT false,
    -- Whether the user administers the instance: the Administracija page
    -- (accounts, invites, mail, jobs, the log; counts of a household's
    -- data, never the data). Only `sitnis admin grant` sets it.
    is_admin        boolean NOT NULL DEFAULT false
);
CREATE UNIQUE INDEX users_email_key ON users (lower(email));

-- Credentials, one row per user. Kept apart from users so the secrets are
-- only read when authenticating, and are never published to PowerSync.
CREATE TABLE auth (
    user_id         uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    -- Argon2id output and its random salt. The key length is the hash's
    -- length.
    password_hash   bytea NOT NULL CHECK (length(password_hash) >= 16),
    password_salt   bytea NOT NULL CHECK (length(password_salt) >= 16),
    -- Argon2id parameters the hash was made with, so they can be raised
    -- later: hashes with older parameters are re-hashed on the next login.
    argon2_time     integer NOT NULL CHECK (argon2_time >= 1),
    argon2_memory   integer NOT NULL CHECK (argon2_memory >= 8),  -- KiB
    argon2_threads  smallint NOT NULL CHECK (argon2_threads BETWEEN 1 AND 255),
    -- Encrypted TOTP secret and its HMAC algorithm; both NULL when TOTP
    -- is off. SHA1 is the default; SHA256 is opt-in.
    totp_key        bytea,
    totp_algorithm  text CHECK (totp_algorithm IN ('SHA1', 'SHA256')),
    -- Last accepted 30-second step, so a code is never accepted twice.
    totp_last_step  bigint,
    CHECK ((totp_key IS NULL) = (totp_algorithm IS NULL))
);

-- Login sessions. Each holds the hash of the session's current token (a
-- JWT); the API checks it on every request, so deleting a row logs that
-- device out at once. Logging in with TOTP enabled creates an unverified
-- session that lasts minutes and only allows the TOTP step; a correct
-- code verifies it.
CREATE TABLE sessions (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- SHA-256 of the current token; replaced on every refresh.
    token_hash  bytea NOT NULL UNIQUE CHECK (length(token_hash) = 32),
    -- The User-Agent header as sent at login (capped at 1024 bytes); parsed
    -- into app, browser, OS and device only for display.
    user_agent  text NOT NULL CHECK (octet_length(user_agent) <= 1024),
    -- Client address at login, updated on refresh.
    ip          inet,
    -- End of the session; moved forward on refresh.
    expires_at  timestamptz NOT NULL,
    -- False until the second factor (TOTP) is verified; true at once for
    -- users without TOTP. Only verified sessions authorize requests.
    verified    boolean NOT NULL DEFAULT false,
    -- The device the session was started on: a random ID the server gives
    -- each browser in a long-lived cookie (apps send X-Device-ID); a new
    -- one when the client sent none. Selects the device's user_settings.
    device_id   uuid NOT NULL
);
CREATE INDEX sessions_user_idx ON sessions (user_id);

-- Registration is by invitation: a link carries a random code, of which
-- only the SHA-256 is stored. Each user may issue 10; one revoked before
-- use doesn't count. Invites made with `sitnis invite` have no creator and
-- no limit. Using one creates the account in the same transaction.
CREATE TABLE registration_invites (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    code_hash   bytea NOT NULL UNIQUE CHECK (length(code_hash) = 32),
    created_by  uuid REFERENCES users (id) ON DELETE CASCADE,
    created_at  timestamptz NOT NULL DEFAULT now(),
    used_by     uuid REFERENCES users (id) ON DELETE SET NULL,
    used_at     timestamptz,
    revoked_at  timestamptz,
    CHECK (used_at IS NULL OR revoked_at IS NULL),
    CHECK (used_by IS NULL OR used_at IS NOT NULL)
);
CREATE INDEX registration_invites_created_by_idx ON registration_invites (created_by);

-- The National Bank of Serbia's official middle exchange rate lists
-- (zvanični srednji kurs dinara), fetched daily: dinars per unit of each
-- currency. The latest list on or before a day is the one in effect; the
-- history is kept.
CREATE TABLE exchange_rate_lists (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    list_date   date NOT NULL UNIQUE,
    nbs_no      integer NOT NULL CHECK (nbs_no > 0),
    fetched_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE exchange_rates (
    list_id   uuid NOT NULL REFERENCES exchange_rate_lists (id) ON DELETE CASCADE,
    currency  char(3) NOT NULL CHECK (currency ~ '^[A-Z]{3}$' AND currency <> 'RSD'),
    unit      integer NOT NULL CHECK (unit > 0),
    middle    numeric(18, 6) NOT NULL CHECK (middle > 0),
    PRIMARY KEY (list_id, currency)
);

-- The days the NBS was asked for the list in effect on them, and the list
-- it answered with: on a day without one of its own (a weekend, a
-- holiday) an earlier one. Spending converts at the list in effect on its
-- day; the server fetches the lists of days with spending that have no
-- list dated on them and aren't here (a backfill), and records each.
CREATE TABLE exchange_rate_days (
    day        date PRIMARY KEY,
    list_date  date NOT NULL REFERENCES exchange_rate_lists (list_date) ON DELETE CASCADE
);

-- Interface preferences, per user and device: font sizes and color modes
-- suit one screen, not all of them. A session finds its row through its
-- device_id; the row outlives sessions (signing out and back in on the
-- same device keeps it). The web UI also keeps a copy in a cookie so pages
-- paint with them before signing in. Not published to PowerSync.
CREATE TABLE user_settings (
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    device_id   uuid NOT NULL,
    -- Root font size in CSS pixels.
    font_size   smallint NOT NULL DEFAULT 16 CHECK (font_size BETWEEN 12 AND 22),
    color_mode  text NOT NULL DEFAULT 'system' CHECK (color_mode IN ('system', 'light', 'dark')),
    accent      text NOT NULL DEFAULT 'teal'
                CHECK (accent IN ('orange', 'olive', 'green', 'teal', 'cyan', 'blue', 'purple', 'pink', 'red')),
    -- The palette behind the accent (pkg/models Themes, ui/src/app.css).
    theme       text NOT NULL DEFAULT 'sitnis'
                CHECK (theme IN ('sitnis', 'racun', 'grafit', 'ponoc', 'kontrast')),
    -- The menu on a computer (a column on the left) as icons only.
    menu_icons  boolean NOT NULL DEFAULT false,
    -- A phone's bottom bar, left to right around Skeniraj (pkg/models
    -- PhoneTabs); the rest are in the top bar's "more" menu.
    phone_tabs  text[] NOT NULL DEFAULT '{home,expenses,search,inbox}'
                CHECK (cardinality(phone_tabs) = 4 AND phone_tabs <@
                       '{home,expenses,search,inbox,stats,obligations,household,files,settings}'::text[]),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, device_id)
);

-- Households group users who share expenses. Every user is in exactly
-- one: a personal household of their own until they join another (by
-- invite code), and a new personal one when they leave. Members can read
-- and change every expense of their household; a user's own expenses
-- move with them when they join or leave.
CREATE TABLE households (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    name        text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 100),
    created_at  timestamptz NOT NULL DEFAULT now()
);

-- One row per user: the household they're in.
CREATE TABLE household_members (
    user_id       uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    household_id  uuid NOT NULL REFERENCES households (id) ON DELETE CASCADE,
    joined_at     timestamptz NOT NULL DEFAULT now(),
    -- For expenses' owner check.
    UNIQUE (user_id, household_id)
);
CREATE INDEX household_members_household_idx ON household_members (household_id);

-- Single-use invite codes. Only the code's SHA-256 is stored. Server-only.
CREATE TABLE household_invites (
    code_hash     bytea PRIMARY KEY,
    household_id  uuid NOT NULL REFERENCES households (id) ON DELETE CASCADE,
    created_by    uuid REFERENCES users (id) ON DELETE SET NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    expires_at    timestamptz NOT NULL,
    used_by       uuid REFERENCES users (id) ON DELETE SET NULL,
    used_at       timestamptz
);
CREATE INDEX household_invites_household_idx ON household_invites (household_id);

-- A household's groups of categories, for statistics only: spending is
-- summed by the groups its categories are in. Automatic categorization
-- never looks at them.
CREATE TABLE category_groups (
    id            uuid PRIMARY KEY DEFAULT uuidv7(),
    household_id  uuid NOT NULL REFERENCES households (id) ON DELETE CASCADE,
    name          text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 60),
    -- The default group (pkg/taxonomy Groups, 1-13) it stands for, kept
    -- when it is renamed; 13 is Ostalo, which can't be deleted: the
    -- household's own categories start there, and a deleted group's go
    -- there. NULL for the household's own groups.
    code          smallint CHECK (code BETWEEN 1 AND 13),
    UNIQUE (household_id, name),
    UNIQUE (household_id, code),
    -- Target for the same-household foreign key below.
    UNIQUE (id, household_id)
);

-- A household's categories, shared by its members.
CREATE TABLE categories (
    id            uuid PRIMARY KEY DEFAULT uuidv7(),
    household_id  uuid NOT NULL REFERENCES households (id) ON DELETE CASCADE,
    name          text NOT NULL,
    -- The taxonomy category (pkg/taxonomy: 1-25 the retail price lists'
    -- government categories, 26-39 sitnis's own) this category stands
    -- for, kept when it is renamed: items automatically categorized with
    -- that code land here. NULL for the household's own.
    code          smallint CHECK (code BETWEEN 1 AND 39),
    -- The group it is counted in for statistics, of the same household.
    -- Checked at the end of the transaction, so a household move can
    -- remap groups and categories together.
    group_id      uuid NOT NULL,
    UNIQUE (household_id, name),
    UNIQUE (household_id, code),
    -- Target for the same-household foreign key below.
    UNIQUE (id, household_id),
    FOREIGN KEY (group_id, household_id) REFERENCES category_groups (id, household_id)
        DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX categories_group_idx ON categories (group_id);

-- A household's budget: how much it means to spend in a month that starts
-- on start_day (1-28; e.g. the 15th, for a payday), against the
-- household's spending as Statistika counts it, in currency. Any member
-- can change it.
CREATE TABLE budgets (
    household_id uuid PRIMARY KEY REFERENCES households (id) ON DELETE CASCADE,
    -- In minor units of currency.
    amount       bigint NOT NULL CHECK (amount > 0),
    currency     char(3) NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    start_day    smallint NOT NULL DEFAULT 1 CHECK (start_day BETWEEN 1 AND 28),
    -- Whether it is split by category group (budget_groups); the split is
    -- kept while it isn't.
    advanced     boolean NOT NULL DEFAULT false,
    updated_at   timestamptz NOT NULL DEFAULT now()
);

-- A budget's split by category group: each group's share in basis points
-- (10000 is all of it), so a new total keeps the split. Shares of groups
-- since deleted go to the rest in proportion; a new group starts at 0.
CREATE TABLE budget_groups (
    household_id uuid NOT NULL REFERENCES budgets (household_id) ON DELETE CASCADE,
    group_id     uuid NOT NULL,
    share        integer NOT NULL CHECK (share BETWEEN 0 AND 10000),
    -- A locked share stays put while the others are moved.
    locked       boolean NOT NULL DEFAULT false,
    PRIMARY KEY (household_id, group_id),
    FOREIGN KEY (group_id, household_id) REFERENCES category_groups (id, household_id)
        ON DELETE CASCADE
);

-- A recurring payment that never ends by itself (Netflix, a gym, an
-- insurance policy): every period it becomes an expense of its owner, by
-- the daily charge job (pkg/services/subscriptions), until it is
-- cancelled. period is 'weekly', 'monthly', 'months' (every `months`
-- months, 2 to 24) or 'yearly'. Charges are counted from anchor_on, so a
-- monthly one from 31 January falls on 28 February, then 31 March;
-- next_due_on is the next charge, a date in Belgrade. A cancelled
-- subscription (cancelled_at) is no longer charged but stays listed,
-- until it is resumed or deleted. website is the service's address;
-- icon_key the stored icon fetched from it (pkg/favicon) and icon_status
-- how fetching it went, NULL exactly when there is no website. It moves
-- with its owner between households. Server-only, not synced.
CREATE TABLE subscriptions (
    id              uuid PRIMARY KEY DEFAULT uuidv7(),
    household_id    uuid NOT NULL REFERENCES households (id) ON DELETE CASCADE,
    owner_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    added_by        uuid REFERENCES users (id) ON DELETE SET NULL,
    name            text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 100),
    amount          bigint NOT NULL CHECK (amount > 0),
    currency        char(3) NOT NULL DEFAULT 'RSD' CHECK (currency ~ '^[A-Z]{3}$'),
    period          text NOT NULL CHECK (period IN ('weekly', 'monthly', 'months', 'yearly')),
    months          smallint CHECK (months BETWEEN 2 AND 24),
    anchor_on       date NOT NULL,
    next_due_on     date NOT NULL,
    cancelled_at    timestamptz,
    website         text CHECK (website ~ '^https?://' AND length(website) <= 2048),
    icon_key        text,
    icon_status     text CHECK (icon_status IN ('pending', 'ready', 'failed')),
    icon_fetched_at timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    CHECK ((period = 'months') = (months IS NOT NULL)),
    CHECK ((website IS NULL) = (icon_status IS NULL)),
    CHECK (icon_key IS NULL OR icon_status = 'ready'),
    -- Target for expenses' same-household foreign key.
    UNIQUE (id, household_id),
    -- The owner is a member of the household; checked at the end of the
    -- transaction, so a household move can update both.
    FOREIGN KEY (owner_id, household_id) REFERENCES household_members (user_id, household_id)
        DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX subscriptions_household_idx ON subscriptions (household_id);
CREATE INDEX subscriptions_owner_idx ON subscriptions (owner_id);
CREATE INDEX subscriptions_due_idx ON subscriptions (next_due_on) WHERE cancelled_at IS NULL;
CREATE INDEX subscriptions_icon_pending_idx ON subscriptions (id) WHERE icon_status = 'pending';

CREATE TABLE expenses (
    id              uuid PRIMARY KEY DEFAULT uuidv7(),
    -- Whose expense it is: a member of its household, who may have added
    -- it or had another member add it for them. It moves with them
    -- between households.
    owner_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- Who entered it; NULL once they delete their account.
    added_by        uuid REFERENCES users (id) ON DELETE SET NULL,
    -- The household that can see and change it: always its owner's.
    household_id    uuid NOT NULL REFERENCES households (id) ON DELETE CASCADE,
    -- invoiceResult.invoiceNumber, e.g. Z8XCEWBB-Z8XCEWBB-91159; identifies
    -- the receipt, so it is imported once. NULL for manual entries.
    invoice_number  text,
    -- invoiceResult.sdcTime
    issued_at       timestamptz NOT NULL,
    -- invoiceResult.totalAmount, in minor units of currency
    total           bigint NOT NULL,
    -- ISO 4217 code; fiscal receipts are always RSD. Items use their
    -- expense's currency.
    currency        char(3) NOT NULL DEFAULT 'RSD' CHECK (currency ~ '^[A-Z]{3}$'),
    -- invoiceRequest.taxId (PIB), businessName and locationName
    tax_id          text,
    merchant        text NOT NULL,
    location        text,
    -- Verification link from the QR code; items are fetched from it.
    url             text,
    -- The group a receipt without items (a lost one, entered by its total)
    -- is counted in, of the same household; NULL when it has items or
    -- nobody has chosen one. Checked at the end of the transaction, like
    -- categories.group_id, so a household move can remap it.
    category_group_id uuid,
    -- How the bill is split among members (see expense_splits): 'equal',
    -- 'percent', 'amounts' or 'items' (by its lines, see
    -- expense_item_splits); NULL when it isn't.
    split_mode      text CHECK (split_mode IN ('equal', 'percent', 'amounts', 'items')),
    -- What people outside the household had of the bill and paid back
    -- (a bar tab with friends), in minor units: it isn't the household's
    -- spending, which is total - outside. With items, the sum of their
    -- outside_total; 0 when all of it is the household's. Only on a
    -- positive bill, and less than all of it.
    outside         bigint NOT NULL DEFAULT 0 CHECK (outside = 0 OR (outside > 0 AND outside < total)),
    -- The receipt's invoice type from its QR code (models.VPInvoiceType: 0
    -- normal, 4 advance; the others aren't purchases and aren't imported).
    -- NULL for manual entries and receipts imported before it was kept.
    invoice_type    smallint CHECK (invoice_type BETWEEN 0 AND 4),
    -- How the receipt was paid, as the tax portal reports it; NULL when it
    -- doesn't say, and for manual entries.
    payment_methods text[] CHECK (payment_methods <@
        ARRAY['card', 'cheque', 'cash', 'instant', 'transfer', 'voucher', 'other']),
    -- The subscription this expense is a charge of, and the date it fell
    -- due; NULL for every other expense, and once the subscription is
    -- deleted. A charge is made once per date.
    subscription_id     uuid REFERENCES subscriptions (id) ON DELETE SET NULL,
    subscription_due_on date,
    UNIQUE (subscription_id, subscription_due_on),
    -- The receipt as the till printed it (the portal's journal, lines
    -- separated by \n, without the QR code), for printing a copy. Stored
    -- with the items; '' when the portal had none; NULL for manual
    -- entries, receipts not fetched yet, and receipts fetched before
    -- 1.6.0, until the receipt jobs catch up.
    journal         text,
    -- Unique per owner, so joining a household never conflicts; imports
    -- also refuse an invoice the household already has.
    UNIQUE (owner_id, invoice_number),
    UNIQUE (id, owner_id),
    UNIQUE (id, household_id),
    FOREIGN KEY (category_group_id, household_id) REFERENCES category_groups (id, household_id)
        DEFERRABLE INITIALLY DEFERRED,
    -- The owner is a member of the household. Checked at the end of the
    -- transaction: a household move updates both.
    CONSTRAINT expenses_owner_member_fkey FOREIGN KEY (owner_id, household_id)
        REFERENCES household_members (user_id, household_id) DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX expenses_household_issued_idx ON expenses (household_id, issued_at DESC);
CREATE INDEX expenses_owner_idx ON expenses (owner_id);
CREATE INDEX expenses_category_group_idx ON expenses (category_group_id) WHERE category_group_id IS NOT NULL;

-- invoiceRequest.items. owner_id and household_id are repeated so sync
-- rules can select a household's items without a join; household_id
-- follows the expense's (ON UPDATE CASCADE).
CREATE TABLE expense_items (
    id            uuid PRIMARY KEY DEFAULT uuidv7(),
    expense_id    uuid NOT NULL,
    owner_id      uuid NOT NULL,
    household_id  uuid NOT NULL,
    category_id   uuid,
    -- name, quantity and totalPrice (minor units of the expense's
    -- currency; negative for discounts). The name is stored exactly as
    -- printed; normalized forms are derived for categorization and never
    -- stored.
    name         text NOT NULL,
    quantity     numeric(12, 3) NOT NULL CHECK (quantity > 0),
    total        bigint NOT NULL,
    -- How much of the line people outside the household had (see
    -- expenses.outside), and its part of total: total * outside_quantity
    -- / quantity, rounded, so all of it is exactly total. The line keeps
    -- its category; only its spending is the household's less this.
    outside_quantity numeric(12, 3) NOT NULL DEFAULT 0 CHECK (outside_quantity >= 0 AND outside_quantity <= quantity),
    outside_total    bigint NOT NULL DEFAULT 0 CHECK (outside_total BETWEEN least(0, total) AND greatest(0, total)),
    -- The product's barcode as GTIN-14 (an EAN-13 with a leading zero),
    -- when the receipt has a valid one.
    gtin         text CHECK (gtin ~ '^[0-9]{14}$'),
    -- Who set category_id: 'user' (also when they cleared it),
    -- 'learned' (automatically, from the household's earlier choices for
    -- the product, see category_choices), 'price_list' (automatically,
    -- from the retail price lists) or 'shop' (automatically, from the
    -- shop's registered activity, when no price list knows the product).
    -- NULL until one happens. Automatic categorization never touches
    -- 'user' items.
    category_source text CHECK (category_source IN ('user', 'learned', 'price_list', 'shop')),
    -- An item can't point at another user's expense, nor at another
    -- household's expense or category. When an expense moves to another
    -- household its items follow; the category check waits for the end
    -- of the transaction, so the move can remap their categories. Given
    -- to another member, its items follow too.
    FOREIGN KEY (expense_id, owner_id) REFERENCES expenses (id, owner_id) ON UPDATE CASCADE ON DELETE CASCADE,
    FOREIGN KEY (expense_id, household_id) REFERENCES expenses (id, household_id)
        ON UPDATE CASCADE ON DELETE CASCADE,
    FOREIGN KEY (category_id, household_id) REFERENCES categories (id, household_id)
        ON DELETE SET NULL (category_id) DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX expense_items_expense_idx ON expense_items (expense_id);
-- Listing a household's items by category (GET /api/v1/items).
CREATE INDEX expense_items_household_category_idx ON expense_items (household_id, category_id);

-- A bill split among household members: each member's part counts as
-- their spending. weight is what the member chose (1 for an equal split,
-- basis points for percentages, minor units for amounts); amount is their
-- part of the total, spread by largest remainder so the parts add up to
-- it, and recomputed when the total changes. The owner's part is always
-- the total minus the others' parts, so a member who leaves or deletes
-- their account hands theirs back; the owner's own row only records that
-- they take part.
CREATE TABLE expense_splits (
    expense_id    uuid NOT NULL,
    household_id  uuid NOT NULL,
    user_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    weight        bigint NOT NULL CHECK (weight > 0),
    amount        bigint NOT NULL CHECK (amount >= 0),
    PRIMARY KEY (expense_id, user_id),
    FOREIGN KEY (expense_id, household_id) REFERENCES expenses (id, household_id)
        ON UPDATE CASCADE ON DELETE CASCADE,
    -- Only members of the bill's household; checked at the end of the
    -- transaction, so a household move can drop the rows first.
    FOREIGN KEY (user_id, household_id) REFERENCES household_members (user_id, household_id)
        DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX expense_splits_user_idx ON expense_splits (user_id);

-- A bill split by items (split_mode 'items'): who had each line of the
-- household's part (total - outside_total). weight is 1 for a line one
-- member had, 1 each for one shared equally, and the member's pieces in
-- thousandths for one divided by pieces; amount is their part of the
-- line, spread by largest remainder and recomputed with it. Like
-- expense_splits, the owner's part of a line is what the others' leave,
-- so a member who leaves hands their lines back; each member's
-- expense_splits amount is the sum of their lines.
CREATE TABLE expense_item_splits (
    item_id       uuid NOT NULL REFERENCES expense_items (id) ON DELETE CASCADE,
    expense_id    uuid NOT NULL,
    household_id  uuid NOT NULL,
    user_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    weight        bigint NOT NULL CHECK (weight > 0),
    amount        bigint NOT NULL,
    PRIMARY KEY (item_id, user_id),
    FOREIGN KEY (expense_id, household_id) REFERENCES expenses (id, household_id)
        ON UPDATE CASCADE ON DELETE CASCADE,
    FOREIGN KEY (user_id, household_id) REFERENCES household_members (user_id, household_id)
        DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX expense_item_splits_expense_idx ON expense_item_splits (expense_id);
CREATE INDEX expense_item_splits_user_idx ON expense_item_splits (user_id);

-- A member's bookmark on one of their household's expenses, to find it
-- again (a warranty, a bill for taxes). Each member's are their own.
-- Like expense_splits, only members of the expense's household; a move
-- between households drops the ones that would cross it (see
-- households.move).
CREATE TABLE expense_bookmarks (
    expense_id    uuid NOT NULL,
    household_id  uuid NOT NULL,
    user_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (expense_id, user_id),
    FOREIGN KEY (expense_id, household_id) REFERENCES expenses (id, household_id)
        ON UPDATE CASCADE ON DELETE CASCADE,
    FOREIGN KEY (user_id, household_id) REFERENCES household_members (user_id, household_id)
        DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX expense_bookmarks_user_idx ON expense_bookmarks (user_id, created_at DESC);

-- An expense paid over time: card installments ('card'), post-dated
-- cheques ('cheques'), a payment put off to later dates ('deferred') or
-- another arrangement ('other'). Its installments (expense_installments)
-- say when each part falls due; spending counts when it does. fee is
-- what the plan costs on top of the total (a bank's fee or interest), in
-- minor units of the expense's currency; it counts as spending too. bank
-- is a free-text label ("Intesa"). Refunds have no plan. The plan and
-- its installments follow their expense to another household (ON UPDATE
-- CASCADE); they name no members, so nothing else needs pruning.
CREATE TABLE expense_plans (
    expense_id    uuid PRIMARY KEY,
    household_id  uuid NOT NULL,
    method        text NOT NULL CHECK (method IN ('card', 'cheques', 'deferred', 'other')),
    fee           bigint NOT NULL DEFAULT 0 CHECK (fee >= 0),
    bank          text CHECK (bank <> ''),
    created_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (expense_id, household_id),
    FOREIGN KEY (expense_id, household_id) REFERENCES expenses (id, household_id)
        ON UPDATE CASCADE ON DELETE CASCADE
);

-- One installment of a plan, 1 to 36 of them numbered n in date order.
-- weight is what was chosen (1 each for equal parts, minor units for a
-- cheque's typed amount); amount is the installment's part of the
-- expense's total, spread by largest remainder so the parts add up to it,
-- and recomputed when the total changes. fee is its part of the plan's
-- fee, spread equally. An installment is paid once due_on has passed
-- (Belgrade time), unless uncashed: a cheque the user marked as not yet
-- cashed stays open. reminded_at is when its cheque reminder was sent, so
-- each is sent once.
CREATE TABLE expense_installments (
    expense_id    uuid NOT NULL,
    household_id  uuid NOT NULL,
    n             smallint NOT NULL CHECK (n BETWEEN 1 AND 36),
    due_on        date NOT NULL,
    weight        bigint NOT NULL CHECK (weight > 0),
    amount        bigint NOT NULL CHECK (amount >= 0),
    fee           bigint NOT NULL DEFAULT 0 CHECK (fee >= 0),
    cheque_number text CHECK (cheque_number <> ''),
    uncashed      boolean NOT NULL DEFAULT false,
    reminded_at   timestamptz,
    PRIMARY KEY (expense_id, n),
    FOREIGN KEY (expense_id, household_id) REFERENCES expense_plans (expense_id, household_id)
        ON UPDATE CASCADE ON DELETE CASCADE
);
-- A household's installments by date (GET /api/v1/obligations, reminders).
CREATE INDEX expense_installments_household_due_idx ON expense_installments (household_id, due_on);

-- Products from the retail chains' published price lists (open data,
-- `sitnis import-prices`), for categorizing items: a barcode or a
-- normalized name and its government category. Server-only, not synced.
-- source is the price list file; importing it again replaces its rows.
CREATE TABLE price_list_products (
    source    text NOT NULL,
    -- GTIN-14; NULL when the published barcode is invalid or a store's
    -- internal code (weighed goods).
    gtin      text CHECK (gtin ~ '^[0-9]{14}$'),
    -- productname.Normalize(name).Key
    name_key  text NOT NULL CHECK (name_key <> ''),
    -- pkg/taxonomy code.
    code      smallint NOT NULL CHECK (code BETWEEN 1 AND 39),
    UNIQUE NULLS NOT DISTINCT (source, gtin, name_key, code)
);
CREATE INDEX price_list_products_gtin_idx ON price_list_products (gtin) WHERE gtin IS NOT NULL;
CREATE INDEX price_list_products_name_key_idx ON price_list_products (name_key);
-- Similar names by trigrams (pg_trgm's %), for names that match no
-- product exactly ("nivea men deo ultimate" ~ "nivea men deo sprej b w
-- ultimate"). GIN with a similarity threshold is far faster here than a
-- GiST nearest-neighbour search.
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE INDEX price_list_products_name_gin_idx ON price_list_products USING gin (name_key gin_trgm_ops);

-- Searching names (pkg/repositories/expenses/match.go): sitnis_fold
-- writes a name in plain Latin (Serbian Cyrillic as Latin, without
-- diacritics, Đ as Dj), sitnis_words is its words through the Serbian
-- stemmer, punctuation as spaces. Both are IMMUTABLE so the indexes below
-- can keep their results; the code calls them by name, so the queries and
-- the indexes can't drift apart. foldText in match.go folds what was
-- typed the same way.
CREATE FUNCTION sitnis_fold(t text) RETURNS text
    LANGUAGE sql IMMUTABLE PARALLEL SAFE
    RETURN replace(replace(translate(
        replace(replace(replace(replace(replace(replace(t,
            'Љ', 'Lj'), 'љ', 'lj'), 'Њ', 'Nj'), 'њ', 'nj'), 'Џ', 'Dz'), 'џ', 'dz'),
        'АБВГДЂЕЖЗИЈКЛМНОПРСТЋУФХЦЧШабвгдђежзијклмнопрстћуфхцчшČĆŽŠčćžš',
        'ABVGDĐEZZIJKLMNOPRSTCUFHCCSabvgdđezzijklmnoprstcufhccsCCZScczs'),
        'Đ', 'Dj'), 'đ', 'dj');

CREATE FUNCTION sitnis_words(t text) RETURNS tsvector
    LANGUAGE sql IMMUTABLE PARALLEL SAFE
    RETURN to_tsvector('serbian'::regconfig, regexp_replace(sitnis_fold(t), '[^a-zA-Z0-9]+', ' ', 'g'));

-- A name matches by its stemmed words (@@) or by containing what was
-- typed (ILIKE '%…%', which trigrams answer from three characters on).
-- Each side of that OR needs its index for either to be used.
CREATE INDEX expense_items_name_words_idx ON expense_items USING gin (sitnis_words(name));
CREATE INDEX expense_items_name_trgm_idx ON expense_items USING gin (sitnis_fold(name) gin_trgm_ops);
CREATE INDEX expenses_merchant_words_idx ON expenses USING gin (sitnis_words(merchant));
CREATE INDEX expenses_merchant_trgm_idx ON expenses USING gin (sitnis_fold(merchant) gin_trgm_ops);

-- A member's category choice on a receipt item, which automatic
-- categorization learns from: a product put in the same category twice
-- goes there from then on. name_key is productname.Normalize(name).Key.
-- The household, category and barcode are the item's own (a 'user'
-- item with a category), so a choice follows its item to another
-- household, and stops counting when its category is deleted or the
-- item cleared. Server-only.
CREATE TABLE category_choices (
    item_id    uuid PRIMARY KEY REFERENCES expense_items (id) ON DELETE CASCADE,
    name_key   text NOT NULL,
    chosen_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX category_choices_name_key_idx ON category_choices (name_key);
CREATE INDEX category_choices_name_gin_idx ON category_choices USING gin (name_key gin_trgm_ops);

-- Registered companies from the business register (APR open data,
-- refreshed weekly): the activity tells what a specialist shop sells.
-- name_key is shops.NameKey(name). Server-only.
CREATE TABLE companies (
    -- Registration number (matični broj).
    mb            text PRIMARY KEY,
    name          text NOT NULL,
    name_key      text NOT NULL,
    municipality  text,
    -- KD2025 activity code.
    activity      text
);
CREATE INDEX companies_name_key_idx ON companies (name_key);
CREATE INDEX companies_name_gin_idx ON companies USING gin (name_key gin_trgm_ops);

-- Which registered company (and activity) a receipt's seller (PIB) was
-- matched to; mb is NULL when none was. Cleared when the register is
-- imported again. Server-only.
CREATE TABLE shop_activities (
    tax_id       text PRIMARY KEY,
    mb           text,
    activity     text,
    resolved_at  timestamptz NOT NULL
);

-- The logos of the shops whose price lists are on data.gov.rs, one per
-- catalog organization (pkg/services/shoplogos). The refresh records
-- the organizations it sees (pending); the worker looks each up for its
-- business number and website, fetches its logo (or the website's icon)
-- and stores it redrawn as a 128 px PNG under file_key, which shows
-- from then on. version counts the stored files, for clients' caches.
-- Not personal data. Server-only.
CREATE TABLE shop_logos (
    org_id      text PRIMARY KEY,
    name        text NOT NULL,
    -- The catalog's logo addresses, as last seen; a change fetches again.
    logo_url    text,
    thumb_url   text,
    -- From the organization: its PIB (9 digits) or registration number
    -- (MB, 8 digits), whichever it gave, and its website.
    tax_id      text CHECK (tax_id ~ '^[0-9]{9}$'),
    mb          text CHECK (mb ~ '^[0-9]{8}$'),
    website     text,
    file_key    text,
    version     integer NOT NULL DEFAULT 0,
    status      text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'ready', 'failed')),
    checked_at  timestamptz,
    -- A logo being fetched again keeps showing the file it has.
    CHECK (status <> 'ready' OR file_key IS NOT NULL)
);
CREATE INDEX shop_logos_mb_idx ON shop_logos (mb) WHERE mb IS NOT NULL;

-- Which logo a receipt seller (PIB) shows: by the organization's PIB, or
-- through the seller's match to a registered company (shop_activities)
-- when the organization gave its MB. Kept when shop_activities is
-- cleared, so old receipts keep their logo. Server-only.
CREATE TABLE shop_logo_sellers (
    tax_id  text PRIMARY KEY,
    org_id  text NOT NULL REFERENCES shop_logos (org_id) ON DELETE CASCADE
);

-- What the daily price list refresh last fetched per source, so an
-- unchanged file is neither downloaded (conditional GET) nor imported
-- (same SHA-256) again. Server-only.
CREATE TABLE price_list_downloads (
    source         text PRIMARY KEY,
    url            text NOT NULL,
    etag           text,
    last_modified  text,
    sha256         text,
    checked_at     timestamptz NOT NULL,
    imported_at    timestamptz,
    -- The last attempt's error; NULL when it succeeded.
    last_error     text
);

-- One row per refresh run; the scheduler catches up when the last
-- finished run is too old. Server-only.
CREATE TABLE price_list_refreshes (
    started_at   timestamptz PRIMARY KEY,
    finished_at  timestamptz,
    checked      integer NOT NULL DEFAULT 0,
    imported     integer NOT NULL DEFAULT 0,
    failed       integer NOT NULL DEFAULT 0,
    categorized  integer NOT NULL DEFAULT 0
);

-- Monthly reports: a PDF of the month's expenses, made for each user on
-- the 1st of the next month and kept in file storage under storage_key.
-- One per user and month, so the job can run again (after downtime)
-- without making two. Server-only.
CREATE TABLE monthly_reports (
    id            uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- The household the report was made for (the user's at the time).
    household_id  uuid NOT NULL REFERENCES households (id) ON DELETE CASCADE,
    -- The month's first day.
    month         date NOT NULL CHECK (extract(day FROM month) = 1),
    -- users.report_scope when it was made.
    scope         text NOT NULL CHECK (scope IN ('household', 'own')),
    storage_key   text NOT NULL CHECK (storage_key <> ''),
    size          integer NOT NULL CHECK (size > 0),
    created_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, month)
);

-- Copies of a user's personal data (GDPR / ZZPL access and portability),
-- asked for in the app and compiled in the background into a ZIP kept in
-- file storage under storage_key. 'pending' until the worker has built it
-- ('ready') or given up ('failed'); while one is pending the account
-- can't be deleted. Ready ones expire after a week. Server-only.
CREATE TABLE data_exports (
    id            uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    status        text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'ready', 'failed')),
    storage_key   text CHECK (storage_key <> ''),
    size          bigint CHECK (size > 0),
    requested_at  timestamptz NOT NULL DEFAULT now(),
    ready_at      timestamptz,
    expires_at    timestamptz,
    -- Why it failed, for the logs; not shown to the user.
    error         text,
    CHECK (status <> 'ready' OR (storage_key IS NOT NULL AND size IS NOT NULL AND ready_at IS NOT NULL AND expires_at IS NOT NULL))
);
CREATE INDEX data_exports_user_idx ON data_exports (user_id, requested_at DESC);
-- One pending export per user.
CREATE UNIQUE INDEX data_exports_pending_key ON data_exports (user_id) WHERE status = 'pending';

-- A user's inbox. A notification is a kind and what it is about, not
-- text: clients word it. read_at is NULL until the user has seen it.
-- 'monthly_report': report_id is ready. 'expense_assigned': actor_id
-- added expense_id for the user, or gave it to them. 'app_updated': the
-- server was updated to app_version. 'expense_split':
-- actor_id split expense_id with the user. 'data_export':
-- export_id is ready to download. 'cheque_due': cheque installment_n of
-- expense_id can be cashed tomorrow. Server-only.
CREATE TABLE notifications (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind        text NOT NULL CHECK (kind IN ('monthly_report', 'expense_assigned', 'data_export', 'expense_split', 'app_updated',
                    'cheque_due')),
    report_id   uuid REFERENCES monthly_reports (id) ON DELETE CASCADE,
    expense_id  uuid REFERENCES expenses (id) ON DELETE CASCADE,
    actor_id    uuid REFERENCES users (id) ON DELETE SET NULL,
    export_id   uuid REFERENCES data_exports (id) ON DELETE CASCADE,
    app_version text,
    created_at  timestamptz NOT NULL DEFAULT now(),
    read_at     timestamptz,
    -- The installment (expense_installments.n) a 'cheque_due' is about.
    installment_n smallint,
    CHECK (kind <> 'monthly_report' OR report_id IS NOT NULL),
    CHECK (kind <> 'expense_assigned' OR expense_id IS NOT NULL),
    CHECK (kind <> 'data_export' OR export_id IS NOT NULL),
    CHECK (kind <> 'expense_split' OR expense_id IS NOT NULL),
    CHECK (kind <> 'app_updated' OR app_version IS NOT NULL),
    CHECK (kind <> 'cheque_due' OR (expense_id IS NOT NULL AND installment_n IS NOT NULL))
);
CREATE INDEX notifications_user_idx ON notifications (user_id, created_at DESC);

-- The last release announced to the users (an 'app_updated' notification
-- each): one row, written when a server first starts and when it starts
-- on a newer release, so each release is announced once. Server-only.
CREATE TABLE app_state (
    id                boolean PRIMARY KEY DEFAULT true CHECK (id),
    announced_version text NOT NULL
);

-- Web Push subscriptions (RFC 8030), one per signed-in browser that turned
-- notifications on. They end with the session: signing out of a device
-- stops its notifications. Server-only.
CREATE TABLE push_subscriptions (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    session_id  uuid NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
    -- The push service URL, and the browser's P-256 public key and auth
    -- secret (base64url) the payload is encrypted with (RFC 8291).
    endpoint    text NOT NULL UNIQUE CHECK (endpoint LIKE 'https://%'),
    p256dh      text NOT NULL,
    auth        text NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX push_subscriptions_user_idx ON push_subscriptions (user_id);
CREATE INDEX push_subscriptions_session_idx ON push_subscriptions (session_id);

-- One-time links mailed to a user: verify the address (48 hours), reset
-- the password (1 hour), or confirm a new address (24 hours). Only the
-- SHA-256 of the token is stored. email is where the link went: the new
-- address for 'change'. Issuing one revokes the user's unused older ones
-- of the same purpose (used_at set). Server-only.
CREATE TABLE email_tokens (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    purpose     text NOT NULL CHECK (purpose IN ('verify', 'reset', 'change')),
    token_hash  bytea NOT NULL UNIQUE CHECK (length(token_hash) = 32),
    email       text NOT NULL CHECK (email <> ''),
    created_at  timestamptz NOT NULL DEFAULT now(),
    expires_at  timestamptz NOT NULL,
    used_at     timestamptz
);
CREATE INDEX email_tokens_user_idx ON email_tokens (user_id, purpose);

-- Outgoing mail, rendered, waiting to be sent or done with: a worker sends
-- due rows (several servers share it with SKIP LOCKED) and retries
-- temporary failures with backoff. The bodies are cleared once sent, as
-- they may hold one-time links; mail given up on keeps them, so an
-- administrator can queue it again, unless its link no longer works (a
-- link is checked before each attempt). Rows are purged after 30 days. A monthly
-- report is attached from file storage (attachment_key) when it is sent.
-- Server-only.
CREATE TABLE email_outbox (
    id               uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id          uuid REFERENCES users (id) ON DELETE CASCADE,
    -- models.EmailKind.
    kind             text NOT NULL CHECK (kind <> ''),
    to_address       text NOT NULL CHECK (to_address <> ''),
    subject          text NOT NULL,
    text_body        text,
    html_body        text,
    -- The List-Unsubscribe link (one-click, RFC 8058).
    unsubscribe_url  text,
    attachment_key   text CHECK (attachment_key <> ''),
    attachment_name  text,
    -- The one-time link's token row, for mail that carries one: it is not
    -- sent once the link has expired or was used.
    token_id         uuid REFERENCES email_tokens (id) ON DELETE SET NULL,
    attempts         smallint NOT NULL DEFAULT 0,
    next_attempt_at  timestamptz NOT NULL DEFAULT now(),
    sent_at          timestamptz,
    failed_at        timestamptz,
    last_error       text,
    created_at       timestamptz NOT NULL DEFAULT now(),
    CHECK (attachment_key IS NULL OR attachment_name IS NOT NULL)
);
CREATE INDEX email_outbox_due_idx ON email_outbox (next_attempt_at) WHERE sent_at IS NULL AND failed_at IS NULL;

-- Records that seeding finished (development only). `sitnis seed` writes
-- its single row only after every seed succeeded, so with -if-empty a run
-- that failed partway seeds again next time. Delete the row to reseed.
CREATE TABLE seed_state (
    id         smallint PRIMARY KEY CHECK (id = 1),
    seeded_at  timestamptz NOT NULL
);

-- The upgrade scripts (docs/upgrade/X.Y.Z.sql) the database has had, one
-- row each, written by `sitnis migrate` in the script's transaction. The
-- server won't start while one built into it is missing. Server-only.
CREATE TABLE schema_migrations (
    version    text PRIMARY KEY,
    applied_at timestamptz NOT NULL DEFAULT now()
);

-- This schema already includes every script up to this release. Keep the
-- list in step with docs/upgrade (pkg/migrate's tests check it).
INSERT INTO schema_migrations (version) VALUES
    ('0.0.5'),
    ('0.0.8'),
    ('0.0.12'),
    ('0.0.17'),
    ('0.0.19'),
    ('0.0.20'),
    ('1.0.0'),
    ('1.1.0'),
    ('1.2.0'),
    ('1.3.0'),
    ('1.5.0'),
    ('1.6.0'),
    ('1.7.0'),
    ('1.8.0'),
    ('1.9.0'),
    ('1.10.0'),
    ('1.11.0'),
    ('1.12.0');

COMMIT;
