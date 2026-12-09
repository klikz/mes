-- Topshirish: oldingi holatni eslab qolish (qabul qilingach/bekor qilinganda avtomatik qaytish uchun)
ALTER TABLE handovers
    ADD COLUMN prev_state     TEXT,
    ADD COLUMN prev_reason_id BIGINT REFERENCES downtime_reasons(id),
    ADD COLUMN prev_note      TEXT NOT NULL DEFAULT '',
    ADD COLUMN prev_run_id    BIGINT REFERENCES runs(id),
    ADD COLUMN closed_by      BIGINT REFERENCES users(id);

-- Scheduler yurak urishi: server o'chiq turgan vaqtni aniqlash uchun (REJA.md 4.7)
CREATE TABLE system_heartbeat (
    id SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    at TIMESTAMPTZ NOT NULL
);
