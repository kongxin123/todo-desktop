ALTER TABLE settings ADD COLUMN font_size INTEGER NOT NULL DEFAULT 0 CHECK (font_size = 0 OR font_size BETWEEN 12 AND 18);
ALTER TABLE settings ADD COLUMN font_style TEXT NOT NULL DEFAULT '' CHECK (font_style IN ('', 'yahei', 'yahei-bold', 'dengxian', 'simsun'));
PRAGMA user_version = 8;
