# Wolf Security — Group Lists (current stage)

## Implemented list navigation and screens
- Lists menu remains a six-row, two-column inline keyboard.
- Back buttons on list detail screens are red.
- Owners, admins, special members, warnings, active bans, and active mutes are read from the existing repositories/tables.
- Owner/admin/member records show Telegram ID, display name, username when available, and expiration when applicable.
- Empty owner/admin/special/moderation lists use a Telegram alert popup.
- Filter words, auto replies, allowed usernames, and allowed-forward channels have Digi-style explanatory pages and action buttons.
- Scheduled posts have a dedicated page showing the live Tehran date/time in Solar Hijri format, the requested explanatory text, an empty-state message, a green Add button, and a red Back button.

## Actions not yet connected to persistent workflows
The Add/Manage buttons for filter words, auto replies, allowed usernames, allowed-forward channels, and scheduled posts currently show an explanatory popup. Their storage tables and full add/edit/remove workflows are not present in the current project schema, so no records are fabricated or accepted yet.

The Admin list includes the requested Clear List button, but it currently displays a confirmation-stage notice rather than deleting records. Destructive clearing will require a dedicated owner-only confirmation flow.

## Owner role limitation
The current schema stores one registered group owner per group. The Owners page therefore displays the existing registered group owner; it does not yet implement multiple bot-owner accounts or the full owner/admin/special permission hierarchy. That requires a coordinated schema and authorization change.

## Scheduled posts limitation
The scheduled-post page is currently a UI stage only. It does not persist or send scheduled group posts yet.
