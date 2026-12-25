# Filter words and group lists

Filter entries are stored per group in `group_filter_words`. A single group-wide action mode is stored in `group_filter_config` and selected through **Lists → Filter words** in the group panel.

## Group commands

- Add: `فیلتر کردن چت جی پی تی` or `AddFilter chat gpt`.
- Remove: `حذف فیلتر چت جی پی تی` or `RemFilter chat gpt`.
- List: `لیست فیلتر` or `FilterList`.
- Clear all: `پاکسازی لیست فیلتر` or `Clean FilterList`.

There are no separate `FilterWarn`, `FilterBan`, or `FilterMute` commands. Choose the global action in the filter settings page: delete only, warn, ban, permanent mute, or temporary mute. When no mode has been selected yet, adding a word defaults to delete-only.

## Runtime behavior

The filter checks ordinary text, media captions, and edited group messages. Matching is case-insensitive, normalizes common Persian/Arabic letter variants, and matches a configured word or phrase within the message. The offending message is deleted before any warning or moderation action is applied. Moderation notices are automatically deleted after 30 seconds.

The filter roster follows the bot-owner list layout. Each word is displayed without a numeric ID and wrapped in a Telegram spoiler entity. Add/remove notices also hide the word behind a spoiler.

## Access and storage

Only authorized Wolf Security office roles and bot admins with the relevant panel/cleanup capability can manage the list. The data is scoped to the current group's database. Existing groups receive the tables automatically through the group migration; no manual SQL import is required.

The interaction state used by the panel's optional multi-entry workflow is in memory; each successfully submitted word is saved immediately.
