-- Run once as a MySQL administrator. Replace the password before execution.
CREATE DATABASE IF NOT EXISTS wolf_security
  CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

CREATE USER IF NOT EXISTS 'wolf_security'@'127.0.0.1' IDENTIFIED BY 'REPLACE_WITH_STRONG_PASSWORD';
GRANT ALL PRIVILEGES ON wolf_security.* TO 'wolf_security'@'127.0.0.1';

-- Group databases are named wolf_group_<telegram_chat_id> (negative IDs use n instead of -).
-- CREATE is global; CRUD/schema privileges are limited to the application's group DB namespace.
GRANT CREATE ON *.* TO 'wolf_security'@'127.0.0.1';
GRANT ALL PRIVILEGES ON `wolf\_group\_%`.* TO 'wolf_security'@'127.0.0.1';
FLUSH PRIVILEGES;
