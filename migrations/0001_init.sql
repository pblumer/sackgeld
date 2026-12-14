-- Sackgeld initial schema.
-- Money is always stored as signed bigint minor units (e.g. Rappen).
-- The ledger (ledger_transactions + ledger_postings) is the single source of financial truth.

CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- ---------------------------------------------------------------------------
-- Settings (instance-wide, e.g. VAPID keys)
-- ---------------------------------------------------------------------------
CREATE TABLE app_settings (
    key        text PRIMARY KEY,
    value      text NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------------
-- Families and identities
-- ---------------------------------------------------------------------------
CREATE TABLE families (
    id         uuid PRIMARY KEY,
    name       text NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
    currency   char(3) NOT NULL DEFAULT 'CHF' CHECK (currency = 'CHF'),
    timezone   text NOT NULL DEFAULT 'Europe/Zurich',
    locale     text NOT NULL DEFAULT 'de-CH' CHECK (locale IN ('de-CH', 'en')),
    is_demo    boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE users (
    id           uuid PRIMARY KEY,
    family_id    uuid NOT NULL REFERENCES families(id) ON DELETE CASCADE,
    role         text NOT NULL CHECK (role IN ('parent', 'child')),
    display_name text NOT NULL CHECK (length(display_name) BETWEEN 1 AND 60),
    -- opaque random WebAuthn user handle
    webauthn_handle bytea NOT NULL UNIQUE,
    locale       text NOT NULL DEFAULT 'de-CH' CHECK (locale IN ('de-CH', 'en')),
    theme        text NOT NULL DEFAULT 'system' CHECK (theme IN ('system', 'light', 'dark')),
    avatar       text NOT NULL DEFAULT 'coin' CHECK (length(avatar) <= 32),
    status       text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'deactivated')),
    created_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, family_id)
);
CREATE INDEX users_family_idx ON users (family_id);

-- A child profile is a user with role 'child'. Parent access to children is explicit.
CREATE TABLE child_access (
    family_id  uuid NOT NULL REFERENCES families(id) ON DELETE CASCADE,
    child_id   uuid NOT NULL,
    parent_id  uuid NOT NULL,
    granted_by uuid,
    granted_at timestamptz NOT NULL DEFAULT now(),
    revoked_at timestamptz,
    PRIMARY KEY (child_id, parent_id),
    FOREIGN KEY (child_id, family_id) REFERENCES users(id, family_id) ON DELETE CASCADE,
    FOREIGN KEY (parent_id, family_id) REFERENCES users(id, family_id) ON DELETE CASCADE
);
CREATE INDEX child_access_parent_idx ON child_access (parent_id) WHERE revoked_at IS NULL;

CREATE TABLE devices (
    id           uuid PRIMARY KEY,
    family_id    uuid NOT NULL REFERENCES families(id) ON DELETE CASCADE,
    user_id      uuid NOT NULL,
    name         text NOT NULL CHECK (length(name) BETWEEN 1 AND 60),
    -- passkey: authenticated with a WebAuthn credential; device_key: fallback long-lived device secret
    kind         text NOT NULL CHECK (kind IN ('passkey', 'device_key')),
    -- sha256 of device secret, only for kind device_key
    secret_hash  bytea UNIQUE,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz,
    revoked_at   timestamptz,
    revoked_by   uuid,
    FOREIGN KEY (user_id, family_id) REFERENCES users(id, family_id) ON DELETE CASCADE,
    CHECK ((kind = 'device_key') = (secret_hash IS NOT NULL))
);
CREATE INDEX devices_user_idx ON devices (user_id);

CREATE TABLE webauthn_credentials (
    id            uuid PRIMARY KEY,
    family_id     uuid NOT NULL REFERENCES families(id) ON DELETE CASCADE,
    user_id       uuid NOT NULL,
    device_id     uuid NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    credential_id bytea NOT NULL UNIQUE,
    -- JSON encoded webauthn.Credential (public key, flags, sign count, ...)
    credential    jsonb NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    last_used_at  timestamptz,
    FOREIGN KEY (user_id, family_id) REFERENCES users(id, family_id) ON DELETE CASCADE
);
CREATE INDEX webauthn_credentials_user_idx ON webauthn_credentials (user_id);

CREATE TABLE sessions (
    id           uuid PRIMARY KEY,
    token_hash   bytea NOT NULL UNIQUE,
    family_id    uuid NOT NULL REFERENCES families(id) ON DELETE CASCADE,
    user_id      uuid NOT NULL,
    device_id    uuid REFERENCES devices(id) ON DELETE CASCADE,
    csrf_secret  bytea NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL,
    revoked_at   timestamptz,
    FOREIGN KEY (user_id, family_id) REFERENCES users(id, family_id) ON DELETE CASCADE
);
CREATE INDEX sessions_user_idx ON sessions (user_id);

-- Short-lived WebAuthn ceremony state (challenge), bound to a random cookie.
CREATE TABLE auth_ceremonies (
    id          uuid PRIMARY KEY,
    token_hash  bytea NOT NULL UNIQUE,
    purpose     text NOT NULL,
    user_id     uuid,
    data        jsonb NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    expires_at  timestamptz NOT NULL
);

CREATE TABLE recovery_codes (
    id         uuid PRIMARY KEY,
    family_id  uuid NOT NULL REFERENCES families(id) ON DELETE CASCADE,
    user_id    uuid NOT NULL,
    code_hash  bytea NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now(),
    used_at    timestamptz,
    FOREIGN KEY (user_id, family_id) REFERENCES users(id, family_id) ON DELETE CASCADE
);

-- Invitations: family setup (bootstrap), parent invitation, child device onboarding,
-- additional device for an existing user. Token is only stored as hash.
CREATE TABLE invitations (
    id          uuid PRIMARY KEY,
    kind        text NOT NULL CHECK (kind IN ('family_setup', 'parent', 'device')),
    family_id   uuid REFERENCES families(id) ON DELETE CASCADE,
    -- for kind 'device': the user that gets a new device
    user_id     uuid REFERENCES users(id) ON DELETE CASCADE,
    -- for kind 'parent': children the invited parent may manage
    child_ids   uuid[] NOT NULL DEFAULT '{}',
    token_hash  bytea NOT NULL UNIQUE,
    created_by  uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    expires_at  timestamptz NOT NULL,
    used_at     timestamptz,
    used_by     uuid REFERENCES users(id) ON DELETE SET NULL,
    revoked_at  timestamptz,
    CHECK (kind = 'family_setup' OR family_id IS NOT NULL),
    CHECK (kind <> 'device' OR user_id IS NOT NULL)
);
CREATE INDEX invitations_family_idx ON invitations (family_id);

-- ---------------------------------------------------------------------------
-- Categories
-- ---------------------------------------------------------------------------
CREATE TABLE categories (
    id          uuid PRIMARY KEY,
    family_id   uuid NOT NULL REFERENCES families(id) ON DELETE CASCADE,
    -- key of a built-in category (localized); NULL for family-specific categories
    builtin_key text,
    -- custom name; overrides the localized built-in name when set
    name        text CHECK (name IS NULL OR length(name) BETWEEN 1 AND 40),
    icon        text NOT NULL DEFAULT 'tag',
    sort_order  int NOT NULL DEFAULT 100,
    archived_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (family_id, builtin_key),
    UNIQUE (id, family_id),
    CHECK (builtin_key IS NOT NULL OR name IS NOT NULL)
);

-- ---------------------------------------------------------------------------
-- Savings goals (account created alongside)
-- ---------------------------------------------------------------------------
CREATE TABLE savings_goals (
    id            uuid PRIMARY KEY,
    family_id     uuid NOT NULL REFERENCES families(id) ON DELETE CASCADE,
    child_id      uuid NOT NULL,
    name          text NOT NULL CHECK (length(name) BETWEEN 1 AND 60),
    description   text NOT NULL DEFAULT '' CHECK (length(description) <= 500),
    target_amount bigint NOT NULL CHECK (target_amount > 0 AND target_amount <= 100000000),
    target_date   date,
    icon          text NOT NULL DEFAULT 'star',
    priority      int NOT NULL DEFAULT 100 CHECK (priority BETWEEN 0 AND 1000),
    state         text NOT NULL DEFAULT 'active' CHECK (state IN ('active', 'paused', 'achieved', 'purchased', 'archived')),
    created_by    uuid,
    created_at    timestamptz NOT NULL DEFAULT now(),
    achieved_at   timestamptz,
    closed_at     timestamptz,
    UNIQUE (id, family_id),
    FOREIGN KEY (child_id, family_id) REFERENCES users(id, family_id) ON DELETE CASCADE
);
CREATE INDEX savings_goals_child_idx ON savings_goals (child_id);

-- ---------------------------------------------------------------------------
-- Accounts
-- ---------------------------------------------------------------------------
CREATE TABLE accounts (
    id         uuid PRIMARY KEY,
    family_id  uuid NOT NULL REFERENCES families(id) ON DELETE CASCADE,
    child_id   uuid,
    kind       text NOT NULL CHECK (kind IN ('pocket', 'cash', 'savings', 'external', 'adjustment')),
    savings_goal_id uuid UNIQUE,
    currency   char(3) NOT NULL DEFAULT 'CHF',
    -- Derived projection of SUM(ledger_postings.amount); maintained only by trigger.
    balance    bigint NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, family_id),
    FOREIGN KEY (child_id, family_id) REFERENCES users(id, family_id) ON DELETE CASCADE,
    FOREIGN KEY (savings_goal_id, family_id) REFERENCES savings_goals(id, family_id) ON DELETE CASCADE,
    -- child asset accounts belong to a child; system accounts belong to the family only
    CHECK ((kind IN ('pocket', 'cash', 'savings')) = (child_id IS NOT NULL)),
    CHECK ((kind = 'savings') = (savings_goal_id IS NOT NULL)),
    -- financial invariant: child asset accounts never become negative
    CHECK (kind NOT IN ('pocket', 'cash', 'savings') OR balance >= 0),
    CHECK (balance BETWEEN -9000000000000000 AND 9000000000000000)
);
CREATE UNIQUE INDEX accounts_child_pocket_uq ON accounts (child_id) WHERE kind = 'pocket';
CREATE UNIQUE INDEX accounts_child_cash_uq ON accounts (child_id) WHERE kind = 'cash';
CREATE UNIQUE INDEX accounts_family_system_uq ON accounts (family_id, kind) WHERE child_id IS NULL;

-- ---------------------------------------------------------------------------
-- Allowance (recurring pocket money)
-- ---------------------------------------------------------------------------
CREATE TABLE allowance_rules (
    id           uuid PRIMARY KEY,
    family_id    uuid NOT NULL REFERENCES families(id) ON DELETE CASCADE,
    child_id     uuid NOT NULL,
    owner_id     uuid NOT NULL,
    name         text NOT NULL CHECK (length(name) BETWEEN 1 AND 60),
    amount       bigint NOT NULL CHECK (amount > 0 AND amount <= 10000000),
    currency     char(3) NOT NULL DEFAULT 'CHF',
    recurrence   text NOT NULL CHECK (recurrence IN ('weekly', 'biweekly', 'monthly')),
    weekday      int CHECK (weekday BETWEEN 0 AND 6),
    day_of_month int CHECK (day_of_month BETWEEN 1 AND 31),
    start_date   date NOT NULL,
    end_date     date,
    timezone     text NOT NULL DEFAULT 'Europe/Zurich',
    paused       boolean NOT NULL DEFAULT false,
    ended        boolean NOT NULL DEFAULT false,
    version      int NOT NULL DEFAULT 1,
    -- next occurrence still to execute (NULL when ended / no further occurrence)
    next_date    date,
    next_due_at  timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, family_id),
    FOREIGN KEY (child_id, family_id) REFERENCES users(id, family_id) ON DELETE CASCADE,
    FOREIGN KEY (owner_id, family_id) REFERENCES users(id, family_id) ON DELETE CASCADE,
    CHECK (recurrence = 'monthly' OR weekday IS NOT NULL),
    CHECK (recurrence <> 'monthly' OR day_of_month IS NOT NULL),
    CHECK (end_date IS NULL OR end_date >= start_date)
);
CREATE INDEX allowance_rules_due_idx ON allowance_rules (next_due_at) WHERE NOT paused AND NOT ended;

CREATE TABLE allowance_rule_versions (
    rule_id     uuid NOT NULL REFERENCES allowance_rules(id) ON DELETE CASCADE,
    version     int NOT NULL,
    snapshot    jsonb NOT NULL,
    changed_by  uuid,
    change      text NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (rule_id, version)
);

CREATE TABLE allowance_occurrences (
    id             uuid PRIMARY KEY,
    rule_id        uuid NOT NULL REFERENCES allowance_rules(id) ON DELETE CASCADE,
    family_id      uuid NOT NULL REFERENCES families(id) ON DELETE CASCADE,
    scheduled_date date NOT NULL,
    status         text NOT NULL CHECK (status IN ('executed', 'failed')),
    attempts       int NOT NULL DEFAULT 1,
    last_error     text,
    transaction_id uuid,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    -- deterministic occurrence identity: one occurrence per rule and date
    UNIQUE (rule_id, scheduled_date)
);

CREATE TABLE savings_allocation_rules (
    id          uuid PRIMARY KEY,
    family_id   uuid NOT NULL REFERENCES families(id) ON DELETE CASCADE,
    child_id    uuid NOT NULL,
    goal_id     uuid NOT NULL,
    -- NULL: applies to every recurring allowance rule of the child
    allowance_rule_id uuid REFERENCES allowance_rules(id) ON DELETE CASCADE,
    kind        text NOT NULL CHECK (kind IN ('fixed', 'percent')),
    -- fixed: minor units; percent: basis points (1/100 %)
    value       bigint NOT NULL CHECK (value > 0),
    priority    int NOT NULL DEFAULT 100,
    active      boolean NOT NULL DEFAULT true,
    created_by  uuid,
    created_at  timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (goal_id, family_id) REFERENCES savings_goals(id, family_id) ON DELETE CASCADE,
    FOREIGN KEY (child_id, family_id) REFERENCES users(id, family_id) ON DELETE CASCADE,
    CHECK (kind <> 'percent' OR value <= 10000),
    CHECK (kind <> 'fixed' OR value <= 10000000)
);

-- ---------------------------------------------------------------------------
-- Requests and reservations
-- ---------------------------------------------------------------------------
CREATE TABLE payment_requests (
    id            uuid PRIMARY KEY,
    family_id     uuid NOT NULL REFERENCES families(id) ON DELETE CASCADE,
    child_id      uuid NOT NULL,
    kind          text NOT NULL CHECK (kind IN ('cash_payout', 'purchase', 'goal_purchase')),
    amount        bigint NOT NULL CHECK (amount > 0 AND amount <= 100000000),
    currency      char(3) NOT NULL DEFAULT 'CHF',
    description   text NOT NULL CHECK (length(description) BETWEEN 1 AND 120),
    notes         text NOT NULL DEFAULT '' CHECK (length(notes) <= 500),
    category_id   uuid,
    savings_goal_id uuid,
    funding_account_id uuid NOT NULL,
    status        text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected', 'cancelled', 'executed', 'expired')),
    responsible_parent_id uuid,
    decided_by    uuid,
    decided_at    timestamptz,
    decision_note text NOT NULL DEFAULT '' CHECK (length(decision_note) <= 500),
    executed_by   uuid,
    executed_at   timestamptz,
    transaction_id uuid,
    expires_at    timestamptz NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, family_id),
    FOREIGN KEY (child_id, family_id) REFERENCES users(id, family_id) ON DELETE CASCADE,
    FOREIGN KEY (funding_account_id, family_id) REFERENCES accounts(id, family_id) ON DELETE CASCADE,
    FOREIGN KEY (savings_goal_id, family_id) REFERENCES savings_goals(id, family_id) ON DELETE CASCADE,
    CHECK ((status = 'executed') = (transaction_id IS NOT NULL))
);
CREATE INDEX payment_requests_child_idx ON payment_requests (child_id, created_at DESC);
CREATE INDEX payment_requests_open_idx ON payment_requests (expires_at) WHERE status IN ('pending', 'approved');

CREATE TABLE reservations (
    id          uuid PRIMARY KEY,
    family_id   uuid NOT NULL REFERENCES families(id) ON DELETE CASCADE,
    account_id  uuid NOT NULL,
    request_id  uuid NOT NULL UNIQUE,
    amount      bigint NOT NULL CHECK (amount > 0),
    status      text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'consumed', 'released')),
    created_at  timestamptz NOT NULL DEFAULT now(),
    closed_at   timestamptz,
    FOREIGN KEY (account_id, family_id) REFERENCES accounts(id, family_id) ON DELETE CASCADE,
    FOREIGN KEY (request_id, family_id) REFERENCES payment_requests(id, family_id) ON DELETE CASCADE
);
CREATE INDEX reservations_active_idx ON reservations (account_id) WHERE status = 'active';

-- ---------------------------------------------------------------------------
-- Ledger
-- ---------------------------------------------------------------------------
CREATE TABLE ledger_transactions (
    id              uuid PRIMARY KEY,
    family_id       uuid NOT NULL REFERENCES families(id) ON DELETE CASCADE,
    child_id        uuid NOT NULL,
    type            text NOT NULL CHECK (type IN (
        'opening_balance', 'allowance', 'manual_allowance', 'deposit', 'gift', 'reward',
        'cash_payout', 'cash_return', 'cash_expense', 'cash_income', 'purchase', 'refund',
        'savings_contribution', 'savings_withdrawal', 'savings_goal_purchase', 'reversal',
        'cash_adjustment')),
    classification  text NOT NULL CHECK (classification IN ('income', 'expense', 'transfer', 'adjustment')),
    currency        char(3) NOT NULL,
    amount          bigint NOT NULL CHECK (amount > 0 AND amount <= 100000000),
    effective_date  date NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    actor_id        uuid,
    origin          text NOT NULL CHECK (origin IN ('user', 'system')),
    entered_by_child boolean NOT NULL DEFAULT false,
    description     text NOT NULL CHECK (length(description) BETWEEN 1 AND 120),
    notes           text NOT NULL DEFAULT '' CHECK (length(notes) <= 500),
    category_id     uuid,
    source_account_id uuid NOT NULL,
    dest_account_id   uuid NOT NULL,
    savings_goal_id uuid,
    request_id      uuid,
    original_id     uuid REFERENCES ledger_transactions(id),
    allowance_occurrence_id uuid,
    idempotency_key text NOT NULL CHECK (length(idempotency_key) BETWEEN 1 AND 200),
    UNIQUE (family_id, idempotency_key),
    UNIQUE (id, family_id),
    FOREIGN KEY (child_id, family_id) REFERENCES users(id, family_id) ON DELETE CASCADE,
    FOREIGN KEY (source_account_id, family_id) REFERENCES accounts(id, family_id),
    FOREIGN KEY (dest_account_id, family_id) REFERENCES accounts(id, family_id),
    FOREIGN KEY (category_id, family_id) REFERENCES categories(id, family_id),
    CHECK (source_account_id <> dest_account_id),
    CHECK ((type = 'reversal') <= (original_id IS NOT NULL)),
    CHECK (origin = 'system' OR actor_id IS NOT NULL)
);
CREATE INDEX ledger_tx_child_idx ON ledger_transactions (child_id, effective_date DESC, created_at DESC);
CREATE INDEX ledger_tx_original_idx ON ledger_transactions (original_id) WHERE original_id IS NOT NULL;
-- at most one reversal per original transaction
CREATE UNIQUE INDEX ledger_tx_single_reversal_uq ON ledger_transactions (original_id) WHERE type = 'reversal';

CREATE TABLE ledger_postings (
    id             bigserial PRIMARY KEY,
    transaction_id uuid NOT NULL,
    family_id      uuid NOT NULL,
    account_id     uuid NOT NULL,
    amount         bigint NOT NULL CHECK (amount <> 0 AND amount BETWEEN -100000000 AND 100000000),
    currency       char(3) NOT NULL,
    FOREIGN KEY (transaction_id, family_id) REFERENCES ledger_transactions(id, family_id) ON DELETE CASCADE,
    FOREIGN KEY (account_id, family_id) REFERENCES accounts(id, family_id) ON DELETE CASCADE
);
CREATE INDEX ledger_postings_tx_idx ON ledger_postings (transaction_id);
CREATE INDEX ledger_postings_account_idx ON ledger_postings (account_id);

-- Purging an entire family (explicit, authorized operation) is the only permitted way
-- to delete ledger rows. It sets this transaction-local flag first.
CREATE FUNCTION sg_purge_allowed() RETURNS boolean LANGUAGE sql STABLE AS $$
    SELECT coalesce(current_setting('sackgeld.family_purge', true), '') = 'on'
$$;

-- Immutability of committed ledger rows.
CREATE FUNCTION sg_ledger_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' AND sg_purge_allowed() THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'ledger rows are immutable (% on %)', TG_OP, TG_TABLE_NAME
        USING ERRCODE = 'restrict_violation';
END $$;

CREATE TRIGGER ledger_transactions_immutable BEFORE UPDATE OR DELETE ON ledger_transactions
    FOR EACH ROW EXECUTE FUNCTION sg_ledger_immutable();
CREATE TRIGGER ledger_postings_immutable BEFORE UPDATE OR DELETE ON ledger_postings
    FOR EACH ROW EXECUTE FUNCTION sg_ledger_immutable();

-- Posting consistency: currency matches account and transaction, family matches.
CREATE FUNCTION sg_posting_check() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    acc_currency char(3);
    tx_currency char(3);
BEGIN
    SELECT currency INTO acc_currency FROM accounts WHERE id = NEW.account_id;
    SELECT currency INTO tx_currency FROM ledger_transactions WHERE id = NEW.transaction_id;
    IF acc_currency IS DISTINCT FROM NEW.currency OR tx_currency IS DISTINCT FROM NEW.currency THEN
        RAISE EXCEPTION 'posting currency mismatch' USING ERRCODE = 'check_violation';
    END IF;
    -- maintain derived balance projection (row lock serialises concurrent writers)
    PERFORM set_config('sackgeld.balance_update', 'on', true);
    UPDATE accounts SET balance = balance + NEW.amount WHERE id = NEW.account_id;
    PERFORM set_config('sackgeld.balance_update', 'off', true);
    RETURN NEW;
END $$;

CREATE TRIGGER ledger_postings_check AFTER INSERT ON ledger_postings
    FOR EACH ROW EXECUTE FUNCTION sg_posting_check();

-- The balance column may only be changed by the posting trigger.
CREATE FUNCTION sg_balance_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.balance IS DISTINCT FROM OLD.balance
       AND coalesce(current_setting('sackgeld.balance_update', true), '') <> 'on' THEN
        RAISE EXCEPTION 'account balance is derived from ledger postings and cannot be updated directly'
            USING ERRCODE = 'restrict_violation';
    END IF;
    IF NEW.kind IS DISTINCT FROM OLD.kind OR NEW.family_id IS DISTINCT FROM OLD.family_id
       OR NEW.child_id IS DISTINCT FROM OLD.child_id OR NEW.currency IS DISTINCT FROM OLD.currency THEN
        RAISE EXCEPTION 'account identity is immutable' USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END $$;

CREATE TRIGGER accounts_balance_guard BEFORE UPDATE ON accounts
    FOR EACH ROW EXECUTE FUNCTION sg_balance_guard();

-- Every transaction must balance to zero and have at least two postings (checked at commit).
CREATE FUNCTION sg_tx_balanced() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    s bigint;
    n int;
BEGIN
    SELECT coalesce(sum(amount), 0), count(*) INTO s, n
      FROM ledger_postings WHERE transaction_id = NEW.id;
    IF n < 2 OR s <> 0 THEN
        RAISE EXCEPTION 'ledger transaction % is unbalanced (sum %, postings %)', NEW.id, s, n
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NULL;
END $$;

CREATE CONSTRAINT TRIGGER ledger_transactions_balanced AFTER INSERT ON ledger_transactions
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION sg_tx_balanced();

-- ---------------------------------------------------------------------------
-- Wishes
-- ---------------------------------------------------------------------------
CREATE TABLE wishes (
    id          uuid PRIMARY KEY,
    family_id   uuid NOT NULL REFERENCES families(id) ON DELETE CASCADE,
    child_id    uuid NOT NULL,
    name        text NOT NULL CHECK (length(name) BETWEEN 1 AND 60),
    price       bigint CHECK (price IS NULL OR (price > 0 AND price <= 100000000)),
    description text NOT NULL DEFAULT '' CHECK (length(description) <= 500),
    link        text NOT NULL DEFAULT '' CHECK (length(link) <= 500),
    priority    int NOT NULL DEFAULT 2 CHECK (priority BETWEEN 1 AND 3),
    icon        text NOT NULL DEFAULT 'gift',
    status      text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'converted', 'archived')),
    goal_id     uuid,
    created_at  timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (child_id, family_id) REFERENCES users(id, family_id) ON DELETE CASCADE
);
CREATE INDEX wishes_child_idx ON wishes (child_id);

-- ---------------------------------------------------------------------------
-- Attachments (receipts, goal and wish images); stored outside the database
-- ---------------------------------------------------------------------------
CREATE TABLE attachments (
    id           uuid PRIMARY KEY,
    family_id    uuid NOT NULL REFERENCES families(id) ON DELETE CASCADE,
    child_id     uuid NOT NULL,
    target_kind  text NOT NULL CHECK (target_kind IN ('transaction', 'goal', 'wish')),
    target_id    uuid NOT NULL,
    storage_key  text NOT NULL UNIQUE,
    content_type text NOT NULL CHECK (content_type IN ('image/jpeg', 'image/png')),
    size_bytes   bigint NOT NULL CHECK (size_bytes > 0),
    created_by   uuid,
    created_at   timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (child_id, family_id) REFERENCES users(id, family_id) ON DELETE CASCADE
);
CREATE INDEX attachments_target_idx ON attachments (target_kind, target_id);

-- ---------------------------------------------------------------------------
-- Notifications, push, outbox
-- ---------------------------------------------------------------------------
CREATE TABLE notifications (
    id         uuid PRIMARY KEY,
    family_id  uuid NOT NULL REFERENCES families(id) ON DELETE CASCADE,
    user_id    uuid NOT NULL,
    kind       text NOT NULL,
    params     jsonb NOT NULL DEFAULT '{}',
    link       text NOT NULL DEFAULT '',
    event_id   uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    read_at    timestamptz,
    UNIQUE (event_id, user_id),
    FOREIGN KEY (user_id, family_id) REFERENCES users(id, family_id) ON DELETE CASCADE
);
CREATE INDEX notifications_user_idx ON notifications (user_id, created_at DESC);

CREATE TABLE push_subscriptions (
    id         uuid PRIMARY KEY,
    family_id  uuid NOT NULL REFERENCES families(id) ON DELETE CASCADE,
    user_id    uuid NOT NULL,
    device_id  uuid REFERENCES devices(id) ON DELETE CASCADE,
    endpoint   text NOT NULL UNIQUE,
    p256dh     text NOT NULL,
    auth       text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    failures   int NOT NULL DEFAULT 0,
    FOREIGN KEY (user_id, family_id) REFERENCES users(id, family_id) ON DELETE CASCADE
);

CREATE TABLE outbox_events (
    id           uuid PRIMARY KEY,
    family_id    uuid REFERENCES families(id) ON DELETE CASCADE,
    kind         text NOT NULL,
    payload      jsonb NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    available_at timestamptz NOT NULL DEFAULT now(),
    attempts     int NOT NULL DEFAULT 0,
    last_error   text,
    processed_at timestamptz,
    failed_at    timestamptz
);
CREATE INDEX outbox_pending_idx ON outbox_events (available_at) WHERE processed_at IS NULL AND failed_at IS NULL;

-- ---------------------------------------------------------------------------
-- Audit
-- ---------------------------------------------------------------------------
CREATE TABLE audit_events (
    id             bigserial PRIMARY KEY,
    -- not a foreign key: audit records of a purged family are anonymised, not deleted
    family_id      uuid,
    actor_id       uuid,
    actor_role     text,
    action         text NOT NULL,
    target_type    text NOT NULL DEFAULT '',
    target_id      text NOT NULL DEFAULT '',
    outcome        text NOT NULL CHECK (outcome IN ('success', 'denied', 'failure')),
    correlation_id text NOT NULL DEFAULT '',
    details        jsonb NOT NULL DEFAULT '{}',
    created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_events_family_idx ON audit_events (family_id, created_at DESC);

-- Simple fixed-window rate limiting shared across application instances.
CREATE TABLE rate_limits (
    key          text NOT NULL,
    window_start timestamptz NOT NULL,
    count        int NOT NULL,
    PRIMARY KEY (key, window_start)
);
