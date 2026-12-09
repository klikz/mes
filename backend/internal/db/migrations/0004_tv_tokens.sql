-- TV rejimi uchun uzoq muddatli, faqat jonli panelni ko'rishga mo'ljallangan kalitlar (token o'zi saqlanmaydi, faqat hash)
CREATE TABLE tv_tokens (
    id           BIGSERIAL PRIMARY KEY,
    name         TEXT        NOT NULL,
    token_hash   TEXT        NOT NULL UNIQUE,
    created_by   BIGINT REFERENCES users(id),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ,
    revoked_at   TIMESTAMPTZ
);
