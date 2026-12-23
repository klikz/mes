-- Yuz tanish (mobil avtorizatsiya va liniya qabul qilishi) uchun foydalanuvchi rasmlari.
-- Har bir foydalanuvchi uchun 1-5 ta rasm; embedding — yuz tavsifi (512 o'lchamli vektor),
-- quality — rasm sifat tekshiruvi natijasi (detected, blur, brightness, face_ratio, ...).
CREATE TABLE user_faces (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT              NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    image_path TEXT                NOT NULL,
    embedding  DOUBLE PRECISION[]  NOT NULL,
    quality    JSONB               NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ         NOT NULL DEFAULT now()
);
CREATE INDEX user_faces_user_idx ON user_faces (user_id);