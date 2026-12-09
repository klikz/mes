-- Tizim ogohlantirishlari holati: bir xil ogohlantirish takror-takror yuborilmasligi va "tiklandi" xabari uchun
CREATE TABLE system_alerts (
    key              TEXT PRIMARY KEY,
    severity         TEXT        NOT NULL DEFAULT 'warning',
    message          TEXT        NOT NULL,
    first_seen       TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_notified_at TIMESTAMPTZ,
    resolved_at      TIMESTAMPTZ,
    occurrences      INTEGER     NOT NULL DEFAULT 1
);
