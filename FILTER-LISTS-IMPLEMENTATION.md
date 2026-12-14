# Filter words and group lists

This update adds group-scoped persistence and runtime behavior for the filter-word list.

## Filter workflow

1. Open **Lists → Filter words → Add**.
2. Select one moderation mode: delete only, warn, permanent ban, permanent mute, or temporary mute.
3. For temporary mute, select a duration (5-minute increments, 5 minutes to 24 hours; default 30 minutes).
4. Send one word or phrase per message. `/done` ends collection.
5. Each entry is saved immediately in the current group's database. Matching is case-insensitive and normalizes common Persian/Arabic letter variants and zero-width direction marks.

The filter checks ordinary text and media captions, including edited messages routed through the existing group-message enforcement path. The selected action is applied when a non-exempt member sends a message containing an active filter entry.

## Exemptions and moderation lists

- The Exempt list displays stored exempt users and supports adding by reply, known `@username`, or numeric Telegram ID.
- While managing exemptions, `/remove <id>` removes an entry and `/done` exits the flow.
- Exempt users, the registered group owner, the configured super owner, Telegram admins, configured bot admins, and active special members are excluded from automatic filter punishment.
- Warning list entries use the latest warning record per user.
- Ban and mute lists continue to be reconstructed from the current group's moderation log and pending expiration schedules.

## Database

Group migration creates `group_filter_config`, `group_filter_words`, and `exempt_members` in each group's own database. Existing groups receive these tables automatically when their group database is opened; no manual SQL import is required.

## Operational requirements

The bot must have permission to delete messages, ban users, and restrict members for the selected action to succeed. If deletion fails, the bot reports that the delete permission should be checked. Failed moderation actions are reported rather than silently treated as successful.

The interaction state used while collecting entries is in memory; already-saved words persist immediately, but a bot restart ends an unfinished `/done` collection session.
