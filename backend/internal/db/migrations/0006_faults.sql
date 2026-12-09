-- Uskuna nosozligi: to'xtatishda nosozlik turi, davom ettirishda bartaraf etilgan yechim.
-- Sabab "nosozlik kiritiladi" deb belgilanadi (requires_fault); nosozlik turlari kutubxonasi (fault_types) avval kiritilganlarni
-- ro'yxatdan tanlash va "oldin qanday bartaraf etilgan" tavsiyasini ko'rsatish uchun.
ALTER TABLE downtime_reasons ADD COLUMN requires_fault BOOLEAN NOT NULL DEFAULT FALSE;
UPDATE downtime_reasons SET requires_fault = TRUE
 WHERE NOT is_system AND category_id IN (SELECT id FROM downtime_categories WHERE name = 'Uskuna');

CREATE TABLE fault_types (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT        NOT NULL,
    is_active  BOOLEAN     NOT NULL DEFAULT TRUE,
    created_by BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX fault_types_name_uq ON fault_types (lower(name));

ALTER TABLE downtimes
    ADD COLUMN fault_id    BIGINT REFERENCES fault_types(id),
    ADD COLUMN resolution  TEXT NOT NULL DEFAULT '',
    ADD COLUMN resolved_by BIGINT REFERENCES users(id);
CREATE INDEX downtimes_fault_idx ON downtimes (fault_id) WHERE fault_id IS NOT NULL;

ALTER TABLE handovers ADD COLUMN prev_fault_id BIGINT REFERENCES fault_types(id);
