-- Example only: run after replacing all values with real Telegram IDs and names.
-- The group owner must start the bot privately after the bot is an administrator
-- in the target group with can_delete_messages and can_restrict_members enabled.
INSERT INTO group_owners
  (telegram_id, username, first_name, last_name, group_chat_id, group_title, active)
VALUES
  (111111111, 'group_owner_username', 'Owner First Name', '', -1001234567890, 'My Telegram Group', TRUE);
