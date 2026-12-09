-- Telegram: chat faollashtirilgan vaqt (eski hodisalar yangi chatga yuborilmasligi uchun)
ALTER TABLE telegram_chats ADD COLUMN activated_at TIMESTAMPTZ;
UPDATE telegram_chats SET activated_at = created_at WHERE status = 'active';
