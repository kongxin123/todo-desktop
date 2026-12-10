ALTER TABLE tasks ADD COLUMN reminder_delivery TEXT NOT NULL DEFAULT '' CHECK (reminder_delivery IN ('', 'desktop', 'dingtalk'));
PRAGMA user_version = 7;
