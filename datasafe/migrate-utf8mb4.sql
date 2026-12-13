-- Migration for existing databases that were created with latin1 columns
-- (e.g. from an older datasafe/create.sql on MariaDB, whose server default is latin1).
--
-- Run with a utf8mb4 client connection, after a full backup, e.g.:
--   mysqldump announcementgo > backup.sql
--   mysql --default-character-set=utf8mb4 announcementgo < datasafe/migrate-utf8mb4.sql

-- Future tables created in this database default to utf8mb4.
ALTER DATABASE announcementgo CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

-- Convert the schema. CONVERT TO transcodes latin1 -> utf8mb4. Rows that were
-- written as raw UTF-8 bytes into latin1 columns (e.g. through a latin1/binary
-- connection) end up double-encoded ("ß" stored as "ÃŸ"); they are repaired below.
-- Note: config.k and config.plugin shrink from VARCHAR(600) to VARCHAR(255),
-- because a utf8mb4 primary key over two VARCHAR(600) columns would exceed
-- the InnoDB 3072-byte key limit. Keys longer than 255 characters will fail.
ALTER TABLE announcementgo.announcement CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
ALTER TABLE announcementgo.config MODIFY k VARCHAR(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL, MODIFY plugin VARCHAR(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL;
ALTER TABLE announcementgo.config CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

-- Preview rows whose text was double-encoded (UTF-8 bytes stored in a latin1 column).
-- The detector compares raw bytes (CAST AS BINARY): a plain LIKE '%Ã%' would also match
-- under utf8mb4_unicode_ci, because that collation treats "Ã" as "a" - which would make the
-- repair UPDATE fail with ERROR 1300 on perfectly fine rows.
SELECT id, header, message FROM announcementgo.announcement WHERE CAST(header AS BINARY) LIKE '%Ã%' OR CAST(header AS BINARY) LIKE '%Â%' OR CAST(message AS BINARY) LIKE '%Ã%' OR CAST(message AS BINARY) LIKE '%Â%';

-- Repair them: decode the double-encoded UTF-8 back to the original text.
-- Review the SELECT above first, then run:
-- UPDATE announcementgo.announcement SET header = CONVERT(BINARY(CONVERT(header USING latin1)) USING utf8mb4), message = CONVERT(BINARY(CONVERT(message USING latin1)) USING utf8mb4) WHERE CAST(header AS BINARY) LIKE '%Ã%' OR CAST(header AS BINARY) LIKE '%Â%' OR CAST(message AS BINARY) LIKE '%Ã%' OR CAST(message AS BINARY) LIKE '%Â%';
