-- MES: boshlang'ich sxema (REJA.md 3-bo'lim)

CREATE EXTENSION IF NOT EXISTS btree_gist;

-- ========== Foydalanuvchilar va huquqlar ==========
CREATE TABLE users (
    id            BIGSERIAL PRIMARY KEY,
    login         TEXT        NOT NULL,
    password_hash TEXT        NOT NULL,
    first_name    TEXT        NOT NULL DEFAULT '',
    last_name     TEXT        NOT NULL DEFAULT '',
    phone         TEXT        NOT NULL DEFAULT '',
    is_active     BOOLEAN     NOT NULL DEFAULT TRUE,
    is_superadmin BOOLEAN     NOT NULL DEFAULT FALSE,
    token_version INTEGER     NOT NULL DEFAULT 0,
    last_login_at TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT users_login_format CHECK (login ~ '^[A-Za-z0-9]+$')
);
CREATE UNIQUE INDEX users_login_lower_uq ON users (lower(login));

CREATE TABLE user_permissions (
    user_id        BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    permission_key TEXT   NOT NULL,
    level          TEXT   NOT NULL CHECK (level IN ('view', 'manage')),
    PRIMARY KEY (user_id, permission_key)
);

-- ========== Ma'lumotnomalar ==========
CREATE TABLE lines (
    id                   BIGSERIAL PRIMARY KEY,
    code                 TEXT        NOT NULL,
    name                 TEXT        NOT NULL,
    is_active            BOOLEAN     NOT NULL DEFAULT TRUE,
    is_archived          BOOLEAN     NOT NULL DEFAULT FALSE,
    sort_order           INTEGER     NOT NULL DEFAULT 0,
    note                 TEXT        NOT NULL DEFAULT '',
    min_downtime_seconds INTEGER     NOT NULL DEFAULT 0 CHECK (min_downtime_seconds >= 0),
    archived_at          TIMESTAMPTZ,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT lines_code_format CHECK (code ~ '^[A-Za-z0-9-]+$')
);
CREATE UNIQUE INDEX lines_code_lower_uq ON lines (lower(code));

CREATE TABLE user_lines (
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    line_id BIGINT NOT NULL REFERENCES lines(id),
    PRIMARY KEY (user_id, line_id)
);

CREATE TABLE shift_schedules (
    id             BIGSERIAL PRIMARY KEY,
    effective_from DATE        NOT NULL,
    shift_no       SMALLINT    NOT NULL CHECK (shift_no >= 1),
    start_time     TIME        NOT NULL,
    end_time       TIME        NOT NULL,
    name           TEXT        NOT NULL DEFAULT '',
    created_by     BIGINT REFERENCES users(id),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (effective_from, shift_no)
);

CREATE TABLE products (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT        NOT NULL,
    prefix     TEXT        NOT NULL,
    index1     TEXT        NOT NULL DEFAULT '',
    index2     TEXT        NOT NULL DEFAULT '',
    comment    TEXT        NOT NULL DEFAULT '',
    deleted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX products_name_lower_uq   ON products (lower(name));
CREATE UNIQUE INDEX products_prefix_lower_uq ON products (lower(prefix));

CREATE TABLE downtime_categories (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT    NOT NULL UNIQUE,
    sort_order INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE downtime_reasons (
    id               BIGSERIAL PRIMARY KEY,
    category_id      BIGINT  NOT NULL REFERENCES downtime_categories(id),
    name             TEXT    NOT NULL,
    kind             TEXT    NOT NULL CHECK (kind IN ('planned', 'unplanned')),
    comment_required BOOLEAN NOT NULL DEFAULT FALSE,
    is_system        BOOLEAN NOT NULL DEFAULT FALSE,
    system_key       TEXT UNIQUE,
    is_active        BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order       INTEGER NOT NULL DEFAULT 0,
    UNIQUE (category_id, name)
);

-- ========== Label shablonlari va printer bog'lamalari ==========
CREATE TABLE label_templates (
    id                    BIGSERIAL PRIMARY KEY,
    name                  TEXT        NOT NULL,
    width_mm              NUMERIC(7,2) NOT NULL CHECK (width_mm > 0),
    height_mm             NUMERIC(7,2) NOT NULL CHECK (height_mm > 0),
    dpi                   INTEGER     NOT NULL DEFAULT 300,
    rotation_deg          INTEGER     NOT NULL DEFAULT 0 CHECK (rotation_deg IN (0, 90)),
    density               INTEGER     NOT NULL DEFAULT 8,
    speed                 INTEGER     NOT NULL DEFAULT 4,
    gap_mm                NUMERIC(5,2) NOT NULL DEFAULT 2,
    use_printer_defaults  BOOLEAN     NOT NULL DEFAULT FALSE,
    size_only             BOOLEAN     NOT NULL DEFAULT FALSE,
    version               INTEGER     NOT NULL DEFAULT 1,
    definition            JSONB       NOT NULL DEFAULT '{"version":1,"elements":[]}',
    is_active             BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE label_template_versions (
    template_id BIGINT      NOT NULL REFERENCES label_templates(id),
    version     INTEGER     NOT NULL,
    snapshot    JSONB       NOT NULL,
    created_by  BIGINT REFERENCES users(id),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (template_id, version)
);

CREATE TABLE line_printers (
    id                   BIGSERIAL PRIMARY KEY,
    line_id              BIGINT      NOT NULL REFERENCES lines(id),
    windows_printer_name TEXT        NOT NULL,
    label_template_id    BIGINT      NOT NULL REFERENCES label_templates(id),
    print_language       TEXT        NOT NULL CHECK (print_language IN ('gdi', 'zpl', 'tspl')),
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (line_id, windows_printer_name, label_template_id)
);

-- ========== Reja ==========
CREATE TABLE plan_days (
    line_id   BIGINT NOT NULL REFERENCES lines(id),
    plan_date DATE   NOT NULL,
    status    TEXT   NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'locked')),
    locked_by BIGINT REFERENCES users(id),
    locked_at TIMESTAMPTZ,
    PRIMARY KEY (line_id, plan_date)
);

CREATE TABLE plan_items (
    id             BIGSERIAL PRIMARY KEY,
    line_id        BIGINT      NOT NULL REFERENCES lines(id),
    plan_date      DATE        NOT NULL,
    shift_no       SMALLINT    NOT NULL CHECK (shift_no >= 1),
    product_id     BIGINT      NOT NULL REFERENCES products(id),
    planned_qty    INTEGER     NOT NULL CHECK (planned_qty >= 0),
    allow_overplan BOOLEAN     NOT NULL DEFAULT FALSE,
    note           TEXT        NOT NULL DEFAULT '',
    version        INTEGER     NOT NULL DEFAULT 1,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (line_id, plan_date, shift_no, product_id)
);
CREATE INDEX plan_items_line_date_idx ON plan_items (line_id, plan_date);

-- ========== Ish jarayoni ==========
CREATE TABLE line_sessions (
    id          BIGSERIAL PRIMARY KEY,
    line_id     BIGINT      NOT NULL REFERENCES lines(id),
    operator_id BIGINT      NOT NULL REFERENCES users(id),
    started_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    ended_at    TIMESTAMPTZ,
    end_reason  TEXT CHECK (end_reason IN ('handover', 'finish', 'forced', 'shift_end'))
);
CREATE UNIQUE INDEX line_sessions_one_open_uq ON line_sessions (line_id) WHERE ended_at IS NULL;

CREATE TABLE runs (
    id           BIGSERIAL PRIMARY KEY,
    plan_item_id BIGINT      NOT NULL REFERENCES plan_items(id),
    line_id      BIGINT      NOT NULL REFERENCES lines(id),
    session_id   BIGINT      NOT NULL REFERENCES line_sessions(id),
    started_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    ended_at     TIMESTAMPTZ,
    status       TEXT        NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'finished')),
    result       TEXT CHECK (result IN ('done', 'not_completed')),
    end_reason   TEXT CHECK (end_reason IN ('operator', 'plan_changed', 'shift_end', 'forced'))
);
CREATE UNIQUE INDEX runs_one_running_uq ON runs (line_id) WHERE status = 'running';
CREATE INDEX runs_plan_item_idx ON runs (plan_item_id);

CREATE TABLE labels (
    id                BIGSERIAL PRIMARY KEY,
    run_id            BIGINT      NOT NULL REFERENCES runs(id),
    line_id           BIGINT      NOT NULL REFERENCES lines(id),
    product_id        BIGINT      NOT NULL REFERENCES products(id),
    serial            TEXT        NOT NULL,
    name_snapshot     TEXT        NOT NULL,
    prefix_snapshot   TEXT        NOT NULL,
    index1_snapshot   TEXT        NOT NULL DEFAULT '',
    index2_snapshot   TEXT        NOT NULL DEFAULT '',
    operator_id       BIGINT      NOT NULL REFERENCES users(id),
    line_printer_id   BIGINT REFERENCES line_printers(id),
    printer_name      TEXT        NOT NULL DEFAULT '',
    template_id       BIGINT REFERENCES label_templates(id),
    template_version  INTEGER,
    status            TEXT        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'printed', 'failed', 'voided')),
    error             TEXT        NOT NULL DEFAULT '',
    printed_at        TIMESTAMPTZ,
    void_reason       TEXT        NOT NULL DEFAULT '',
    voided_by         BIGINT REFERENCES users(id),
    voided_at         TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX labels_serial_uq ON labels (serial);
CREATE INDEX labels_line_printed_idx ON labels (line_id, printed_at) WHERE status = 'printed';
CREATE INDEX labels_run_idx ON labels (run_id);

CREATE TABLE label_reprints (
    id           BIGSERIAL PRIMARY KEY,
    label_id     BIGINT      NOT NULL REFERENCES labels(id),
    operator_id  BIGINT      NOT NULL REFERENCES users(id),
    reason       TEXT        NOT NULL DEFAULT '',
    printer_name TEXT        NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE serial_counters (
    prefix       TEXT    NOT NULL,
    counter_date DATE    NOT NULL,
    last_value   INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (prefix, counter_date)
);

CREATE TABLE downtimes (
    id         BIGSERIAL PRIMARY KEY,
    line_id    BIGINT      NOT NULL REFERENCES lines(id),
    run_id     BIGINT REFERENCES runs(id),
    session_id BIGINT REFERENCES line_sessions(id),
    reason_id  BIGINT      NOT NULL REFERENCES downtime_reasons(id),
    started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ended_at   TIMESTAMPTZ,
    note       TEXT        NOT NULL DEFAULT '',
    source     TEXT        NOT NULL DEFAULT 'operator' CHECK (source IN ('operator', 'handover', 'system')),
    ignored    BOOLEAN     NOT NULL DEFAULT FALSE
);
CREATE UNIQUE INDEX downtimes_one_open_uq ON downtimes (line_id) WHERE ended_at IS NULL;
CREATE INDEX downtimes_line_started_idx ON downtimes (line_id, started_at);

CREATE TABLE handovers (
    id               BIGSERIAL PRIMARY KEY,
    line_id          BIGINT      NOT NULL REFERENCES lines(id),
    from_session_id  BIGINT      NOT NULL REFERENCES line_sessions(id),
    to_session_id    BIGINT REFERENCES line_sessions(id),
    status           TEXT        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'accepted', 'cancelled', 'forced')),
    equipment_status TEXT        NOT NULL DEFAULT 'ok' CHECK (equipment_status IN ('ok', 'problem')),
    problem_note     TEXT        NOT NULL DEFAULT '',
    note             TEXT        NOT NULL DEFAULT '',
    started_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    closed_at        TIMESTAMPTZ
);
CREATE UNIQUE INDEX handovers_one_pending_uq ON handovers (line_id) WHERE status = 'pending';

CREATE TABLE handover_events (
    id          BIGSERIAL PRIMARY KEY,
    handover_id BIGINT      NOT NULL REFERENCES handovers(id),
    at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    user_id     BIGINT REFERENCES users(id),
    kind        TEXT        NOT NULL CHECK (kind IN ('problem_set', 'problem_resolved', 'rejected', 'comment')),
    note        TEXT        NOT NULL DEFAULT ''
);

-- Liniya holati davrlari (REJA.md 4.6): davrlar kesishmaydi
CREATE TABLE line_state_events (
    id         BIGSERIAL PRIMARY KEY,
    line_id    BIGINT      NOT NULL REFERENCES lines(id),
    state      TEXT        NOT NULL CHECK (state IN ('no_operator', 'waiting', 'running', 'stopped', 'handover', 'shift_end', 'not_planned', 'system_down')),
    reason_id  BIGINT REFERENCES downtime_reasons(id),
    run_id     BIGINT REFERENCES runs(id),
    session_id BIGINT REFERENCES line_sessions(id),
    started_at TIMESTAMPTZ NOT NULL,
    ended_at   TIMESTAMPTZ,
    CONSTRAINT line_state_events_order CHECK (ended_at IS NULL OR ended_at >= started_at),
    CONSTRAINT line_state_events_no_overlap EXCLUDE USING gist (
        line_id WITH =,
        tstzrange(started_at, ended_at) WITH &&
    )
);
CREATE UNIQUE INDEX line_state_events_one_open_uq ON line_state_events (line_id) WHERE ended_at IS NULL;
CREATE INDEX line_state_events_line_time_idx ON line_state_events (line_id, started_at);

CREATE TABLE line_status (
    line_id     BIGINT PRIMARY KEY REFERENCES lines(id),
    state       TEXT        NOT NULL DEFAULT 'no_operator',
    run_id      BIGINT REFERENCES runs(id),
    session_id  BIGINT REFERENCES line_sessions(id),
    operator_id BIGINT REFERENCES users(id),
    changed_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ========== Chop etish hodisalari (metrika) ==========
CREATE TABLE print_events (
    id           BIGSERIAL PRIMARY KEY,
    line_id      BIGINT REFERENCES lines(id),
    label_id     BIGINT REFERENCES labels(id),
    printer_name TEXT        NOT NULL DEFAULT '',
    language     TEXT        NOT NULL DEFAULT '',
    ok           BOOLEAN     NOT NULL,
    stage        TEXT        NOT NULL DEFAULT 'ok',
    error        TEXT        NOT NULL DEFAULT '',
    meta         JSONB       NOT NULL DEFAULT '{}',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX print_events_created_idx ON print_events (created_at);

-- ========== Telegram ==========
CREATE TABLE telegram_chats (
    id              BIGSERIAL PRIMARY KEY,
    chat_id         BIGINT      NOT NULL UNIQUE,
    kind            TEXT        NOT NULL CHECK (kind IN ('private', 'group', 'supergroup', 'channel')),
    title           TEXT        NOT NULL DEFAULT '',
    username        TEXT        NOT NULL DEFAULT '',
    status          TEXT        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'active', 'blocked', 'removed')),
    added_by        TEXT        NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_sent_at    TIMESTAMPTZ,
    last_error      TEXT        NOT NULL DEFAULT ''
);

CREATE TABLE telegram_chat_types (
    chat_id     BIGINT NOT NULL REFERENCES telegram_chats(id) ON DELETE CASCADE,
    report_type TEXT   NOT NULL,
    PRIMARY KEY (chat_id, report_type)
);

CREATE TABLE telegram_outbox (
    id           BIGSERIAL PRIMARY KEY,
    chat_id      BIGINT      NOT NULL REFERENCES telegram_chats(id),
    report_type  TEXT        NOT NULL,
    body         TEXT        NOT NULL,
    dedupe_key   TEXT,
    status       TEXT        NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'sent', 'failed')),
    attempts     INTEGER     NOT NULL DEFAULT 0,
    next_attempt TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    sent_at      TIMESTAMPTZ,
    error        TEXT        NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX telegram_outbox_dedupe_uq ON telegram_outbox (chat_id, dedupe_key) WHERE dedupe_key IS NOT NULL;
CREATE INDEX telegram_outbox_queue_idx ON telegram_outbox (next_attempt) WHERE status = 'queued';

-- ========== Boshqa ==========
CREATE TABLE audit_log (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT REFERENCES users(id),
    action     TEXT        NOT NULL,
    entity     TEXT        NOT NULL DEFAULT '',
    entity_id  TEXT        NOT NULL DEFAULT '',
    old_value  JSONB,
    new_value  JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX audit_log_created_idx ON audit_log (created_at);
CREATE INDEX audit_log_entity_idx ON audit_log (entity, entity_id);

CREATE TABLE idempotency_keys (
    key        TEXT        PRIMARY KEY,
    user_id    BIGINT,
    response   JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ========== Boshlang'ich ma'lumotlar: tizim sabablari va standart toifalar ==========
INSERT INTO downtime_categories (name, sort_order) VALUES
    ('Topshirish', 1),
    ('Tanaffus', 2),
    ('Texnik xizmat', 3),
    ('Uskuna', 4),
    ('Material', 5),
    ('Sifat', 6),
    ('Tashkiliy', 7),
    ('Boshqa', 8);

INSERT INTO downtime_reasons (category_id, name, kind, comment_required, is_system, system_key, sort_order)
SELECT id, 'Topshirish', 'planned', FALSE, TRUE, 'handover', 1 FROM downtime_categories WHERE name = 'Topshirish';
INSERT INTO downtime_reasons (category_id, name, kind, comment_required, is_system, system_key, sort_order)
SELECT id, 'Smena tugadi', 'planned', FALSE, TRUE, 'shift_end', 2 FROM downtime_categories WHERE name = 'Topshirish';
INSERT INTO downtime_reasons (category_id, name, kind, comment_required, is_system, system_key, sort_order)
SELECT id, 'Uskuna muammosi', 'unplanned', FALSE, TRUE, 'equipment_problem', 1 FROM downtime_categories WHERE name = 'Uskuna';

INSERT INTO downtime_reasons (category_id, name, kind, comment_required, sort_order)
SELECT c.id, v.name, v.kind, v.comment_required, v.sort_order
FROM downtime_categories c
JOIN (VALUES
    ('Tanaffus',      'Obed',                'planned',   FALSE, 1),
    ('Tanaffus',      'Choyxona',            'planned',   FALSE, 2),
    ('Texnik xizmat', 'Rejali ta''mirlash',  'planned',   FALSE, 1),
    ('Texnik xizmat', 'Tozalash',            'planned',   FALSE, 2),
    ('Uskuna',        'Avariya',             'unplanned', FALSE, 2),
    ('Uskuna',        'Sozlash',             'unplanned', FALSE, 3),
    ('Uskuna',        'Printer nosoz',       'unplanned', FALSE, 4),
    ('Material',      'Xomashyo yo''q',      'unplanned', FALSE, 1),
    ('Material',      'Komplektatsiya',      'unplanned', FALSE, 2),
    ('Sifat',         'Sifat tekshiruvi',    'unplanned', FALSE, 1),
    ('Sifat',         'Sozlash (sifat)',     'unplanned', FALSE, 2),
    ('Tashkiliy',     'Reja yo''q',          'unplanned', FALSE, 1),
    ('Tashkiliy',     'Buyruq kutish',       'unplanned', FALSE, 2),
    ('Boshqa',        'Boshqa',              'unplanned', TRUE,  1)
) AS v(category, name, kind, comment_required, sort_order) ON v.category = c.name;

-- Standart smenalar (UI orqali o'zgartiriladi)
INSERT INTO shift_schedules (effective_from, shift_no, start_time, end_time, name) VALUES
    ('2000-01-01', 1, '08:00', '20:00', '1-smena'),
    ('2000-01-01', 2, '20:00', '08:00', '2-smena');
