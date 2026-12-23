# Reference for the Blood port

Pictures of the Go version of Scritto at commit `2fec050`, taken on 23 December 2026 on Linux with made-up mail only.
They show how the app is today. No real account, email or Mac was used.

- `go-app/`: the app, one folder for each area, light and dark. 2 pixels for each point, lossless WebP.
- `website/`: scritto.app from `server/`, 1440 px (`-wide`) and 390 px (`-narrow`) wide, whole pages.

A name ending in `-staged` is a state demo mail can't reach, so its values were set by hand. The layout is real.

## Which design to follow

The three Paraframe exports were already in the repository and are on this branch. Paraframe itself can't be
reached from a cloud session, so edits made on the boards after these dates are not here.

| Folder | What | Exported |
| --- | --- | --- |
| `design/scritto-new/` | The approved redesign of the app, with `SPEC.md` and `design-guide.md`. Follow this one first | 11 December 2026 |
| `paraframe-export/` | The earlier app board, 54 frames. Use it for screens the redesign doesn't have | 6 December 2026 |
| `paraframe-export-website-v2/` | The website, 22 pictures | Added 23 December 2026 |

Where a design and a picture here differ, the picture shows what the Go app does now.

## Pictures

### 01-start

Licence key, trial and adding the first mail account.

- `licence-first-start`: [light](go-app/01-start/licence-first-start-light.webp), [dark](go-app/01-start/licence-first-start-dark.webp)
- `licence-trial-ended-staged`: [light](go-app/01-start/licence-trial-ended-staged-light.webp), [dark](go-app/01-start/licence-trial-ended-staged-dark.webp)
- `licence-wrong-key`: [light](go-app/01-start/licence-wrong-key-light.webp), [dark](go-app/01-start/licence-wrong-key-dark.webp)
- `welcome-add-your-mail`: [light](go-app/01-start/welcome-add-your-mail-light.webp), [dark](go-app/01-start/welcome-add-your-mail-dark.webp)
- `welcome-fastmail`: [light](go-app/01-start/welcome-fastmail-light.webp), [dark](go-app/01-start/welcome-fastmail-dark.webp)
- `welcome-gmail`: [light](go-app/01-start/welcome-gmail-light.webp), [dark](go-app/01-start/welcome-gmail-dark.webp)
- `welcome-icloud`: [light](go-app/01-start/welcome-icloud-light.webp), [dark](go-app/01-start/welcome-icloud-dark.webp)
- `welcome-other`: [light](go-app/01-start/welcome-other-light.webp), [dark](go-app/01-start/welcome-other-dark.webp)
- `welcome-other-missing-address`: [light](go-app/01-start/welcome-other-missing-address-light.webp), [dark](go-app/01-start/welcome-other-missing-address-dark.webp)
- `welcome-other-set-up-manually`: [light](go-app/01-start/welcome-other-set-up-manually-light.webp), [dark](go-app/01-start/welcome-other-set-up-manually-dark.webp)
- `welcome-outlook`: [light](go-app/01-start/welcome-outlook-light.webp), [dark](go-app/01-start/welcome-outlook-dark.webp)
- `welcome-proton`: [light](go-app/01-start/welcome-proton-light.webp), [dark](go-app/01-start/welcome-proton-dark.webp)
- `welcome-thunderbird-not-found`: [light](go-app/01-start/welcome-thunderbird-not-found-light.webp), [dark](go-app/01-start/welcome-thunderbird-not-found-dark.webp)

### 02-overview

The first page: up next, agenda, bundles, hidden row actions, undo.

- `licence-during-trial-staged`: [light](go-app/02-overview/licence-during-trial-staged-light.webp), [dark](go-app/02-overview/licence-during-trial-staged-dark.webp)
- `overview-all-done-staged`: [light](go-app/02-overview/overview-all-done-staged-light.webp), [dark](go-app/02-overview/overview-all-done-staged-dark.webp)
- `overview`: [light](go-app/02-overview/overview-light.webp), [dark](go-app/02-overview/overview-dark.webp)
- `overview-deleted-undo`: [light](go-app/02-overview/overview-deleted-undo-light.webp), [dark](go-app/02-overview/overview-deleted-undo-dark.webp)
- `overview-during-trial-staged`: [light](go-app/02-overview/overview-during-trial-staged-light.webp), [dark](go-app/02-overview/overview-during-trial-staged-dark.webp)
- `overview-problems-staged`: [light](go-app/02-overview/overview-problems-staged-light.webp), [dark](go-app/02-overview/overview-problems-staged-dark.webp)
- `overview-row-actions`: [light](go-app/02-overview/overview-row-actions-light.webp), [dark](go-app/02-overview/overview-row-actions-dark.webp)
- `overview-row-actions-email`: [light](go-app/02-overview/overview-row-actions-email-light.webp), [dark](go-app/02-overview/overview-row-actions-email-dark.webp)
- `overview-row-actions-new-sender`: [light](go-app/02-overview/overview-row-actions-new-sender-light.webp), [dark](go-app/02-overview/overview-row-actions-new-sender-dark.webp)
- `overview-row-actions-todoist`: [light](go-app/02-overview/overview-row-actions-todoist-light.webp), [dark](go-app/02-overview/overview-row-actions-todoist-dark.webp)
- `overview-whole-page`: [light](go-app/02-overview/overview-whole-page-light.webp), [dark](go-app/02-overview/overview-whole-page-dark.webp)

### 03-inbox

Inbox, Done, Spam, All mail, one account, bundles, Later, filters and their suggestions.

- `all-mail`: [light](go-app/03-inbox/all-mail-light.webp), [dark](go-app/03-inbox/all-mail-dark.webp)
- `archived-account`: [light](go-app/03-inbox/archived-account-light.webp), [dark](go-app/03-inbox/archived-account-dark.webp)
- `archived-account-settings-menu`: [light](go-app/03-inbox/archived-account-settings-menu-light.webp), [dark](go-app/03-inbox/archived-account-settings-menu-dark.webp)
- `bundle-all-read`: [light](go-app/03-inbox/bundle-all-read-light.webp), [dark](go-app/03-inbox/bundle-all-read-dark.webp)
- `bundle-newsletters`: [light](go-app/03-inbox/bundle-newsletters-light.webp), [dark](go-app/03-inbox/bundle-newsletters-dark.webp)
- `bundle-notifications`: [light](go-app/03-inbox/bundle-notifications-light.webp), [dark](go-app/03-inbox/bundle-notifications-dark.webp)
- `inbox`: [light](go-app/03-inbox/inbox-light.webp), [dark](go-app/03-inbox/inbox-dark.webp)
- `inbox-done-undo`: [light](go-app/03-inbox/inbox-done-undo-light.webp), [dark](go-app/03-inbox/inbox-done-undo-dark.webp)
- `inbox-filter-typing-date-before`: [light](go-app/03-inbox/inbox-filter-typing-date-before-light.webp), [dark](go-app/03-inbox/inbox-filter-typing-date-before-dark.webp)
- `inbox-filter-typing-date-italian`: [light](go-app/03-inbox/inbox-filter-typing-date-italian-light.webp), [dark](go-app/03-inbox/inbox-filter-typing-date-italian-dark.webp)
- `inbox-filter-typing-date-week`: [light](go-app/03-inbox/inbox-filter-typing-date-week-light.webp), [dark](go-app/03-inbox/inbox-filter-typing-date-week-dark.webp)
- `inbox-filter-typing-date-year`: [light](go-app/03-inbox/inbox-filter-typing-date-year-light.webp), [dark](go-app/03-inbox/inbox-filter-typing-date-year-dark.webp)
- `inbox-filter-typing-person`: [light](go-app/03-inbox/inbox-filter-typing-person-light.webp), [dark](go-app/03-inbox/inbox-filter-typing-person-dark.webp)
- `inbox-filtered-by-person`: [light](go-app/03-inbox/inbox-filtered-by-person-light.webp), [dark](go-app/03-inbox/inbox-filtered-by-person-dark.webp)
- `inbox-filters-menu`: [light](go-app/03-inbox/inbox-filters-menu-light.webp), [dark](go-app/03-inbox/inbox-filters-menu-dark.webp)
- `inbox-nothing-matches`: [light](go-app/03-inbox/inbox-nothing-matches-light.webp), [dark](go-app/03-inbox/inbox-nothing-matches-dark.webp)
- `inbox-of-one-account`: [light](go-app/03-inbox/inbox-of-one-account-light.webp), [dark](go-app/03-inbox/inbox-of-one-account-dark.webp)
- `inbox-put-off-undo`: [light](go-app/03-inbox/inbox-put-off-undo-light.webp), [dark](go-app/03-inbox/inbox-put-off-undo-dark.webp)
- `inbox-row-actions`: [light](go-app/03-inbox/inbox-row-actions-light.webp), [dark](go-app/03-inbox/inbox-row-actions-dark.webp)
- `inbox-scrolled`: [light](go-app/03-inbox/inbox-scrolled-light.webp), [dark](go-app/03-inbox/inbox-scrolled-dark.webp)
- `inbox-unread-only`: [light](go-app/03-inbox/inbox-unread-only-light.webp), [dark](go-app/03-inbox/inbox-unread-only-dark.webp)
- `inbox-with-done-mail`: [light](go-app/03-inbox/inbox-with-done-mail-light.webp), [dark](go-app/03-inbox/inbox-with-done-mail-dark.webp)
- `later-conversation-bring-back`: [light](go-app/03-inbox/later-conversation-bring-back-light.webp), [dark](go-app/03-inbox/later-conversation-bring-back-dark.webp)
- `later`: [light](go-app/03-inbox/later-light.webp), [dark](go-app/03-inbox/later-dark.webp)
- `later-empty`: [light](go-app/03-inbox/later-empty-light.webp), [dark](go-app/03-inbox/later-empty-dark.webp)
- `spam`: [light](go-app/03-inbox/spam-light.webp), [dark](go-app/03-inbox/spam-dark.webp)
- `spam-empty`: [light](go-app/03-inbox/spam-empty-light.webp), [dark](go-app/03-inbox/spam-empty-dark.webp)

### 04-conversation

One conversation: its menus, to-dos and events made from it, invitation, phishing warning, find, reply box.

- `conversation-add-event`: [light](go-app/04-conversation/conversation-add-event-light.webp), [dark](go-app/04-conversation/conversation-add-event-dark.webp)
- `conversation-add-menu`: [light](go-app/04-conversation/conversation-add-menu-light.webp), [dark](go-app/04-conversation/conversation-add-menu-dark.webp)
- `conversation-add-reminder`: [light](go-app/04-conversation/conversation-add-reminder-light.webp), [dark](go-app/04-conversation/conversation-add-reminder-dark.webp)
- `conversation-add-todo`: [light](go-app/04-conversation/conversation-add-todo-light.webp), [dark](go-app/04-conversation/conversation-add-todo-dark.webp)
- `conversation-attachment`: [light](go-app/04-conversation/conversation-attachment-light.webp), [dark](go-app/04-conversation/conversation-attachment-dark.webp)
- `conversation`: [light](go-app/04-conversation/conversation-light.webp), [dark](go-app/04-conversation/conversation-dark.webp)
- `conversation-find`: [light](go-app/04-conversation/conversation-find-light.webp), [dark](go-app/04-conversation/conversation-find-dark.webp)
- `conversation-find-person-chosen`: [light](go-app/04-conversation/conversation-find-person-chosen-light.webp), [dark](go-app/04-conversation/conversation-find-person-chosen-dark.webp)
- `conversation-find-person`: [light](go-app/04-conversation/conversation-find-person-light.webp), [dark](go-app/04-conversation/conversation-find-person-dark.webp)
- `conversation-invitation-accepted`: [light](go-app/04-conversation/conversation-invitation-accepted-light.webp), [dark](go-app/04-conversation/conversation-invitation-accepted-dark.webp)
- `conversation-invitation`: [light](go-app/04-conversation/conversation-invitation-light.webp), [dark](go-app/04-conversation/conversation-invitation-dark.webp)
- `conversation-invitation-declined`: [light](go-app/04-conversation/conversation-invitation-declined-light.webp), [dark](go-app/04-conversation/conversation-invitation-declined-dark.webp)
- `conversation-later-menu`: [light](go-app/04-conversation/conversation-later-menu-light.webp), [dark](go-app/04-conversation/conversation-later-menu-dark.webp)
- `conversation-later-typed`: [light](go-app/04-conversation/conversation-later-typed-light.webp), [dark](go-app/04-conversation/conversation-later-typed-dark.webp)
- `conversation-link-an-issue`: [light](go-app/04-conversation/conversation-link-an-issue-light.webp), [dark](go-app/04-conversation/conversation-link-an-issue-dark.webp)
- `conversation-linked-passage`: [light](go-app/04-conversation/conversation-linked-passage-light.webp), [dark](go-app/04-conversation/conversation-linked-passage-dark.webp)
- `conversation-more-menu`: [light](go-app/04-conversation/conversation-more-menu-light.webp), [dark](go-app/04-conversation/conversation-more-menu-dark.webp)
- `conversation-move-sender`: [light](go-app/04-conversation/conversation-move-sender-light.webp), [dark](go-app/04-conversation/conversation-move-sender-dark.webp)
- `conversation-newsletter`: [light](go-app/04-conversation/conversation-newsletter-light.webp), [dark](go-app/04-conversation/conversation-newsletter-dark.webp)
- `conversation-phishing-warning`: [light](go-app/04-conversation/conversation-phishing-warning-light.webp), [dark](go-app/04-conversation/conversation-phishing-warning-dark.webp)
- `conversation-remote-images-as-text`: [light](go-app/04-conversation/conversation-remote-images-as-text-light.webp), [dark](go-app/04-conversation/conversation-remote-images-as-text-dark.webp)
- `conversation-sender-details`: [light](go-app/04-conversation/conversation-sender-details-light.webp), [dark](go-app/04-conversation/conversation-sender-details-dark.webp)
- `conversation-text-selected-add`: [light](go-app/04-conversation/conversation-text-selected-add-light.webp), [dark](go-app/04-conversation/conversation-text-selected-add-dark.webp)
- `conversation-thread-all-open`: [light](go-app/04-conversation/conversation-thread-all-open-light.webp), [dark](go-app/04-conversation/conversation-thread-all-open-dark.webp)
- `conversation-thread`: [light](go-app/04-conversation/conversation-thread-light.webp), [dark](go-app/04-conversation/conversation-thread-dark.webp)
- `reply-box-open`: [light](go-app/04-conversation/reply-box-open-light.webp), [dark](go-app/04-conversation/reply-box-open-dark.webp)
- `reply-box-reminder-menu`: [light](go-app/04-conversation/reply-box-reminder-menu-light.webp), [dark](go-app/04-conversation/reply-box-reminder-menu-dark.webp)
- `reply-box-sending`: [light](go-app/04-conversation/reply-box-sending-light.webp), [dark](go-app/04-conversation/reply-box-sending-dark.webp)
- `reply-box-written`: [light](go-app/04-conversation/reply-box-written-light.webp), [dark](go-app/04-conversation/reply-box-written-dark.webp)
- `reply-draft-from-claude-code-staged`: [light](go-app/04-conversation/reply-draft-from-claude-code-staged-light.webp), [dark](go-app/04-conversation/reply-draft-from-claude-code-staged-dark.webp)
- `reply-draft-needs-ai-app`: [light](go-app/04-conversation/reply-draft-needs-ai-app-light.webp), [dark](go-app/04-conversation/reply-draft-needs-ai-app-dark.webp)
- `reply-sending-and-not-sent-staged`: [light](go-app/04-conversation/reply-sending-and-not-sent-staged-light.webp), [dark](go-app/04-conversation/reply-sending-and-not-sent-staged-dark.webp)

### 05-composer

What the composer shows, drawn without its window. Its real window is in 15-real-window.

- `composer-attachment`: [light](go-app/05-composer/composer-attachment-light.webp), [dark](go-app/05-composer/composer-attachment-dark.webp)
- `composer-cc-bcc`: [light](go-app/05-composer/composer-cc-bcc-light.webp), [dark](go-app/05-composer/composer-cc-bcc-dark.webp)
- `composer-dragging-a-file`: [light](go-app/05-composer/composer-dragging-a-file-light.webp), [dark](go-app/05-composer/composer-dragging-a-file-dark.webp)
- `composer-forward`: [light](go-app/05-composer/composer-forward-light.webp), [dark](go-app/05-composer/composer-forward-dark.webp)
- `composer-from-menu`: [light](go-app/05-composer/composer-from-menu-light.webp), [dark](go-app/05-composer/composer-from-menu-dark.webp)
- `composer-new`: [light](go-app/05-composer/composer-new-light.webp), [dark](go-app/05-composer/composer-new-dark.webp)
- `composer-reminder-menu`: [light](go-app/05-composer/composer-reminder-menu-light.webp), [dark](go-app/05-composer/composer-reminder-menu-dark.webp)
- `composer-reply`: [light](go-app/05-composer/composer-reply-light.webp), [dark](go-app/05-composer/composer-reply-dark.webp)
- `composer-reply-quote-open`: [light](go-app/05-composer/composer-reply-quote-open-light.webp), [dark](go-app/05-composer/composer-reply-quote-open-dark.webp)
- `composer-written`: [light](go-app/05-composer/composer-written-light.webp), [dark](go-app/05-composer/composer-written-dark.webp)
- `composer-wrong-address`: [light](go-app/05-composer/composer-wrong-address-light.webp), [dark](go-app/05-composer/composer-wrong-address-dark.webp)

### 06-todo

To-dos, lists, an open to-do and its menus.

- `todo-added`: [light](go-app/06-todo/todo-added-light.webp), [dark](go-app/06-todo/todo-added-dark.webp)
- `todo`: [light](go-app/06-todo/todo-light.webp), [dark](go-app/06-todo/todo-dark.webp)
- `todo-done-offers-reply`: [light](go-app/06-todo/todo-done-offers-reply-light.webp), [dark](go-app/06-todo/todo-done-offers-reply-dark.webp)
- `todo-empty-staged`: [light](go-app/06-todo/todo-empty-staged-light.webp), [dark](go-app/06-todo/todo-empty-staged-dark.webp)
- `todo-lists-menu`: [light](go-app/06-todo/todo-lists-menu-light.webp), [dark](go-app/06-todo/todo-lists-menu-dark.webp)
- `todo-one-list`: [light](go-app/06-todo/todo-one-list-light.webp), [dark](go-app/06-todo/todo-one-list-dark.webp)
- `todo-open`: [light](go-app/06-todo/todo-open-light.webp), [dark](go-app/06-todo/todo-open-dark.webp)
- `todo-open-day-menu`: [light](go-app/06-todo/todo-open-day-menu-light.webp), [dark](go-app/06-todo/todo-open-day-menu-dark.webp)
- `todo-open-from-email`: [light](go-app/06-todo/todo-open-from-email-light.webp), [dark](go-app/06-todo/todo-open-from-email-dark.webp)
- `todo-open-from-email-whole`: [light](go-app/06-todo/todo-open-from-email-whole-light.webp), [dark](go-app/06-todo/todo-open-from-email-whole-dark.webp)
- `todo-open-list-menu`: [light](go-app/06-todo/todo-open-list-menu-light.webp), [dark](go-app/06-todo/todo-open-list-menu-dark.webp)
- `todo-open-todoist`: [light](go-app/06-todo/todo-open-todoist-light.webp), [dark](go-app/06-todo/todo-open-todoist-dark.webp)
- `todo-row-actions`: [light](go-app/06-todo/todo-row-actions-light.webp), [dark](go-app/06-todo/todo-row-actions-dark.webp)
- `todo-typing-a-new-one`: [light](go-app/06-todo/todo-typing-a-new-one-light.webp), [dark](go-app/06-todo/todo-typing-a-new-one-dark.webp)
- `todo-waiting-for-a-reply-staged`: [light](go-app/06-todo/todo-waiting-for-a-reply-staged-light.webp), [dark](go-app/06-todo/todo-waiting-for-a-reply-staged-dark.webp)
- `todo-whole-page`: [light](go-app/06-todo/todo-whole-page-light.webp), [dark](go-app/06-todo/todo-whole-page-dark.webp)
- `todo-with-done`: [light](go-app/06-todo/todo-with-done-light.webp), [dark](go-app/06-todo/todo-with-done-dark.webp)

### 07-work-items

GitHub and Linear items.

- `github-issue-without-comments`: [light](go-app/07-work-items/github-issue-without-comments-light.webp), [dark](go-app/07-work-items/github-issue-without-comments-dark.webp)
- `github-issue-writing-a-comment`: [light](go-app/07-work-items/github-issue-writing-a-comment-light.webp), [dark](go-app/07-work-items/github-issue-writing-a-comment-dark.webp)
- `github-merge`: [light](go-app/07-work-items/github-merge-light.webp), [dark](go-app/07-work-items/github-merge-dark.webp)
- `github-pull-request`: [light](go-app/07-work-items/github-pull-request-light.webp), [dark](go-app/07-work-items/github-pull-request-dark.webp)
- `linear-issue`: [light](go-app/07-work-items/linear-issue-light.webp), [dark](go-app/07-work-items/linear-issue-dark.webp)

### 08-calendar

Week, month, event panel and its menus, dragging, adding a calendar.

- `calendar-add-a-calendar`: [light](go-app/08-calendar/calendar-add-a-calendar-light.webp), [dark](go-app/08-calendar/calendar-add-a-calendar-dark.webp)
- `calendar-add-fastmail`: [light](go-app/08-calendar/calendar-add-fastmail-light.webp), [dark](go-app/08-calendar/calendar-add-fastmail-dark.webp)
- `calendar-add-google`: [light](go-app/08-calendar/calendar-add-google-light.webp), [dark](go-app/08-calendar/calendar-add-google-dark.webp)
- `calendar-add-icloud`: [light](go-app/08-calendar/calendar-add-icloud-light.webp), [dark](go-app/08-calendar/calendar-add-icloud-dark.webp)
- `calendar-add-on-this-computer`: [light](go-app/08-calendar/calendar-add-on-this-computer-light.webp), [dark](go-app/08-calendar/calendar-add-on-this-computer-dark.webp)
- `calendar-add-other-caldav`: [light](go-app/08-calendar/calendar-add-other-caldav-light.webp), [dark](go-app/08-calendar/calendar-add-other-caldav-dark.webp)
- `calendar-calendars-menu`: [light](go-app/08-calendar/calendar-calendars-menu-light.webp), [dark](go-app/08-calendar/calendar-calendars-menu-dark.webp)
- `calendar-dragging-a-new-event`: [light](go-app/08-calendar/calendar-dragging-a-new-event-light.webp), [dark](go-app/08-calendar/calendar-dragging-a-new-event-dark.webp)
- `calendar-event-alert-menu`: [light](go-app/08-calendar/calendar-event-alert-menu-light.webp), [dark](go-app/08-calendar/calendar-event-alert-menu-dark.webp)
- `calendar-event-calendar-menu`: [light](go-app/08-calendar/calendar-event-calendar-menu-light.webp), [dark](go-app/08-calendar/calendar-event-calendar-menu-dark.webp)
- `calendar-event`: [light](go-app/08-calendar/calendar-event-light.webp), [dark](go-app/08-calendar/calendar-event-dark.webp)
- `calendar-event-day-menu`: [light](go-app/08-calendar/calendar-event-day-menu-light.webp), [dark](go-app/08-calendar/calendar-event-day-menu-dark.webp)
- `calendar-month`: [light](go-app/08-calendar/calendar-month-light.webp), [dark](go-app/08-calendar/calendar-month-dark.webp)
- `calendar-new-event`: [light](go-app/08-calendar/calendar-new-event-light.webp), [dark](go-app/08-calendar/calendar-new-event-dark.webp)
- `calendar-next-month`: [light](go-app/08-calendar/calendar-next-month-light.webp), [dark](go-app/08-calendar/calendar-next-month-dark.webp)
- `calendar-offer-from-account-staged`: [light](go-app/08-calendar/calendar-offer-from-account-staged-light.webp), [dark](go-app/08-calendar/calendar-offer-from-account-staged-dark.webp)
- `calendar-repeating-event`: [light](go-app/08-calendar/calendar-repeating-event-light.webp), [dark](go-app/08-calendar/calendar-repeating-event-dark.webp)
- `calendar-take-notes-for-the-call`: [light](go-app/08-calendar/calendar-take-notes-for-the-call-light.webp), [dark](go-app/08-calendar/calendar-take-notes-for-the-call-dark.webp)
- `calendar-week`: [light](go-app/08-calendar/calendar-week-light.webp), [dark](go-app/08-calendar/calendar-week-dark.webp)
- `calendar-week-tall-window`: [light](go-app/08-calendar/calendar-week-tall-window-light.webp), [dark](go-app/08-calendar/calendar-week-tall-window-dark.webp)

### 09-notes

Notes list, open note, filter.

- `note-new`: [light](go-app/09-notes/note-new-light.webp), [dark](go-app/09-notes/note-new-dark.webp)
- `note-open`: [light](go-app/09-notes/note-open-light.webp), [dark](go-app/09-notes/note-open-dark.webp)
- `notes`: [light](go-app/09-notes/notes-light.webp), [dark](go-app/09-notes/notes-dark.webp)
- `notes-empty-staged`: [light](go-app/09-notes/notes-empty-staged-light.webp), [dark](go-app/09-notes/notes-empty-staged-dark.webp)
- `notes-filtered`: [light](go-app/09-notes/notes-filtered-light.webp), [dark](go-app/09-notes/notes-filtered-dark.webp)
- `notes-nothing-found`: [light](go-app/09-notes/notes-nothing-found-light.webp), [dark](go-app/09-notes/notes-nothing-found-dark.webp)

### 10-new-senders

Letting new senders in, and blocked senders.

- `blocked-senders`: [light](go-app/10-new-senders/blocked-senders-light.webp), [dark](go-app/10-new-senders/blocked-senders-dark.webp)
- `blocked-senders-none`: [light](go-app/10-new-senders/blocked-senders-none-light.webp), [dark](go-app/10-new-senders/blocked-senders-none-dark.webp)
- `new-senders-allowed-undo`: [light](go-app/10-new-senders/new-senders-allowed-undo-light.webp), [dark](go-app/10-new-senders/new-senders-allowed-undo-dark.webp)
- `new-senders-blocked-undo`: [light](go-app/10-new-senders/new-senders-blocked-undo-light.webp), [dark](go-app/10-new-senders/new-senders-blocked-undo-dark.webp)
- `new-senders`: [light](go-app/10-new-senders/new-senders-light.webp), [dark](go-app/10-new-senders/new-senders-dark.webp)
- `new-senders-none-left`: [light](go-app/10-new-senders/new-senders-none-left-light.webp), [dark](go-app/10-new-senders/new-senders-none-left-dark.webp)

### 11-settings

Settings, accounts, addresses, rules, connections, Claude Code and Codex.

- `add-account`: [light](go-app/11-settings/add-account-light.webp), [dark](go-app/11-settings/add-account-dark.webp)
- `blocked-senders-empty`: [light](go-app/11-settings/blocked-senders-empty-light.webp), [dark](go-app/11-settings/blocked-senders-empty-dark.webp)
- `claude-code-off`: [light](go-app/11-settings/claude-code-off-light.webp), [dark](go-app/11-settings/claude-code-off-dark.webp)
- `claude-code-off-whole-page`: [light](go-app/11-settings/claude-code-off-whole-page-light.webp), [dark](go-app/11-settings/claude-code-off-whole-page-dark.webp)
- `claude-code-on-with-activity-staged`: [light](go-app/11-settings/claude-code-on-with-activity-staged-light.webp), [dark](go-app/11-settings/claude-code-on-with-activity-staged-dark.webp)
- `claude-code-setup-command`: [light](go-app/11-settings/claude-code-setup-command-light.webp), [dark](go-app/11-settings/claude-code-setup-command-dark.webp)
- `connections-add-jira`: [light](go-app/11-settings/connections-add-jira-light.webp), [dark](go-app/11-settings/connections-add-jira-dark.webp)
- `connections`: [light](go-app/11-settings/connections-light.webp), [dark](go-app/11-settings/connections-dark.webp)
- `connections-menu`: [light](go-app/11-settings/connections-menu-light.webp), [dark](go-app/11-settings/connections-menu-dark.webp)
- `connections-needs-reconnecting-staged`: [light](go-app/11-settings/connections-needs-reconnecting-staged-light.webp), [dark](go-app/11-settings/connections-needs-reconnecting-staged-dark.webp)
- `rules`: [light](go-app/11-settings/rules-light.webp), [dark](go-app/11-settings/rules-dark.webp)
- `rules-field-menu`: [light](go-app/11-settings/rules-field-menu-light.webp), [dark](go-app/11-settings/rules-field-menu-dark.webp)
- `rules-none`: [light](go-app/11-settings/rules-none-light.webp), [dark](go-app/11-settings/rules-none-dark.webp)
- `sender-addresses`: [light](go-app/11-settings/sender-addresses-light.webp), [dark](go-app/11-settings/sender-addresses-dark.webp)
- `settings-account-menu`: [light](go-app/11-settings/settings-account-menu-light.webp), [dark](go-app/11-settings/settings-account-menu-dark.webp)
- `settings-account-problem-and-paused-staged`: [light](go-app/11-settings/settings-account-problem-and-paused-staged-light.webp), [dark](go-app/11-settings/settings-account-problem-and-paused-staged-dark.webp)
- `settings-archive-account`: [light](go-app/11-settings/settings-archive-account-light.webp), [dark](go-app/11-settings/settings-archive-account-dark.webp)
- `settings`: [light](go-app/11-settings/settings-light.webp), [dark](go-app/11-settings/settings-dark.webp)
- `settings-remove-account`: [light](go-app/11-settings/settings-remove-account-light.webp), [dark](go-app/11-settings/settings-remove-account-dark.webp)
- `settings-sign-in-again-staged`: [light](go-app/11-settings/settings-sign-in-again-staged-light.webp), [dark](go-app/11-settings/settings-sign-in-again-staged-dark.webp)
- `settings-whole-page`: [light](go-app/11-settings/settings-whole-page-light.webp), [dark](go-app/11-settings/settings-whole-page-dark.webp)

### 12-palette

The ⌘K palette.

- `palette-capture-event`: [light](go-app/12-palette/palette-capture-event-light.webp), [dark](go-app/12-palette/palette-capture-event-dark.webp)
- `palette-capture-todo`: [light](go-app/12-palette/palette-capture-todo-light.webp), [dark](go-app/12-palette/palette-capture-todo-dark.webp)
- `palette`: [light](go-app/12-palette/palette-light.webp), [dark](go-app/12-palette/palette-dark.webp)
- `palette-go-to`: [light](go-app/12-palette/palette-go-to-light.webp), [dark](go-app/12-palette/palette-go-to-dark.webp)
- `palette-in-a-conversation`: [light](go-app/12-palette/palette-in-a-conversation-light.webp), [dark](go-app/12-palette/palette-in-a-conversation-dark.webp)
- `palette-search`: [light](go-app/12-palette/palette-search-light.webp), [dark](go-app/12-palette/palette-search-dark.webp)

### 13-themes

Overview, Inbox and a conversation in each of the six themes. Night is always dark.

- `clay-conversation`: [light](go-app/13-themes/clay-conversation-light.webp), [dark](go-app/13-themes/clay-conversation-dark.webp)
- `clay-inbox`: [light](go-app/13-themes/clay-inbox-light.webp), [dark](go-app/13-themes/clay-inbox-dark.webp)
- `clay-overview`: [light](go-app/13-themes/clay-overview-light.webp), [dark](go-app/13-themes/clay-overview-dark.webp)
- `harbour-conversation`: [light](go-app/13-themes/harbour-conversation-light.webp), [dark](go-app/13-themes/harbour-conversation-dark.webp)
- `harbour-inbox`: [light](go-app/13-themes/harbour-inbox-light.webp), [dark](go-app/13-themes/harbour-inbox-dark.webp)
- `harbour-overview`: [light](go-app/13-themes/harbour-overview-light.webp), [dark](go-app/13-themes/harbour-overview-dark.webp)
- `lilac-conversation`: [light](go-app/13-themes/lilac-conversation-light.webp), [dark](go-app/13-themes/lilac-conversation-dark.webp)
- `lilac-inbox`: [light](go-app/13-themes/lilac-inbox-light.webp), [dark](go-app/13-themes/lilac-inbox-dark.webp)
- `lilac-overview`: [light](go-app/13-themes/lilac-overview-light.webp), [dark](go-app/13-themes/lilac-overview-dark.webp)
- `night-conversation`: [dark](go-app/13-themes/night-conversation-dark.webp)
- `night-inbox`: [dark](go-app/13-themes/night-inbox-dark.webp)
- `night-overview`: [dark](go-app/13-themes/night-overview-dark.webp)
- `paper-conversation`: [light](go-app/13-themes/paper-conversation-light.webp), [dark](go-app/13-themes/paper-conversation-dark.webp)
- `paper-inbox`: [light](go-app/13-themes/paper-inbox-light.webp), [dark](go-app/13-themes/paper-inbox-dark.webp)
- `paper-overview`: [light](go-app/13-themes/paper-overview-light.webp), [dark](go-app/13-themes/paper-overview-dark.webp)
- `sage-conversation`: [light](go-app/13-themes/sage-conversation-light.webp), [dark](go-app/13-themes/sage-conversation-dark.webp)
- `sage-inbox`: [light](go-app/13-themes/sage-inbox-light.webp), [dark](go-app/13-themes/sage-inbox-dark.webp)
- `sage-overview`: [light](go-app/13-themes/sage-overview-light.webp), [dark](go-app/13-themes/sage-overview-dark.webp)

### 14-window-sizes

The main pages at 1680, 900, 560 and 480 px wide, light only.

- `medium-900-calendar`: [light](go-app/14-window-sizes/medium-900-calendar-light.webp)
- `medium-900-conversation`: [light](go-app/14-window-sizes/medium-900-conversation-light.webp)
- `medium-900-inbox`: [light](go-app/14-window-sizes/medium-900-inbox-light.webp)
- `medium-900-notes`: [light](go-app/14-window-sizes/medium-900-notes-light.webp)
- `medium-900-overview`: [light](go-app/14-window-sizes/medium-900-overview-light.webp)
- `medium-900-settings`: [light](go-app/14-window-sizes/medium-900-settings-light.webp)
- `medium-900-todo`: [light](go-app/14-window-sizes/medium-900-todo-light.webp)
- `narrow-560-calendar`: [light](go-app/14-window-sizes/narrow-560-calendar-light.webp)
- `narrow-560-conversation`: [light](go-app/14-window-sizes/narrow-560-conversation-light.webp)
- `narrow-560-inbox`: [light](go-app/14-window-sizes/narrow-560-inbox-light.webp)
- `narrow-560-notes`: [light](go-app/14-window-sizes/narrow-560-notes-light.webp)
- `narrow-560-overview`: [light](go-app/14-window-sizes/narrow-560-overview-light.webp)
- `narrow-560-settings`: [light](go-app/14-window-sizes/narrow-560-settings-light.webp)
- `narrow-560-todo`: [light](go-app/14-window-sizes/narrow-560-todo-light.webp)
- `smallest-480-calendar`: [light](go-app/14-window-sizes/smallest-480-calendar-light.webp)
- `smallest-480-conversation`: [light](go-app/14-window-sizes/smallest-480-conversation-light.webp)
- `smallest-480-inbox`: [light](go-app/14-window-sizes/smallest-480-inbox-light.webp)
- `smallest-480-notes`: [light](go-app/14-window-sizes/smallest-480-notes-light.webp)
- `smallest-480-overview`: [light](go-app/14-window-sizes/smallest-480-overview-light.webp)
- `smallest-480-settings`: [light](go-app/14-window-sizes/smallest-480-settings-light.webp)
- `smallest-480-todo`: [light](go-app/14-window-sizes/smallest-480-todo-light.webp)
- `wide-1680-calendar`: [light](go-app/14-window-sizes/wide-1680-calendar-light.webp)
- `wide-1680-conversation`: [light](go-app/14-window-sizes/wide-1680-conversation-light.webp)
- `wide-1680-inbox`: [light](go-app/14-window-sizes/wide-1680-inbox-light.webp)
- `wide-1680-notes`: [light](go-app/14-window-sizes/wide-1680-notes-light.webp)
- `wide-1680-overview`: [light](go-app/14-window-sizes/wide-1680-overview-light.webp)
- `wide-1680-settings`: [light](go-app/14-window-sizes/wide-1680-settings-light.webp)
- `wide-1680-todo`: [light](go-app/14-window-sizes/wide-1680-todo-light.webp)

### 15-real-window

The real Linux app in a window: HTML email drawn by WebKit, selected and found text, folded quotes, inline image and files, and the composer window.

- `composer-over-inbox`: [light](go-app/15-real-window/composer-over-inbox-light.webp), [dark](go-app/15-real-window/composer-over-inbox-dark.webp)
- `composer-window-cc-bcc`: [light](go-app/15-real-window/composer-window-cc-bcc-light.webp), [dark](go-app/15-real-window/composer-window-cc-bcc-dark.webp)
- `composer-window-forward`: [light](go-app/15-real-window/composer-window-forward-light.webp), [dark](go-app/15-real-window/composer-window-forward-dark.webp)
- `composer-window-from-menu`: [light](go-app/15-real-window/composer-window-from-menu-light.webp), [dark](go-app/15-real-window/composer-window-from-menu-dark.webp)
- `composer-window-new`: [light](go-app/15-real-window/composer-window-new-light.webp), [dark](go-app/15-real-window/composer-window-new-dark.webp)
- `composer-window-reminder-menu`: [light](go-app/15-real-window/composer-window-reminder-menu-light.webp), [dark](go-app/15-real-window/composer-window-reminder-menu-dark.webp)
- `composer-window-reply`: [light](go-app/15-real-window/composer-window-reply-light.webp), [dark](go-app/15-real-window/composer-window-reply-dark.webp)
- `composer-window-written`: [light](go-app/15-real-window/composer-window-written-light.webp), [dark](go-app/15-real-window/composer-window-written-dark.webp)
- `html-email-add-from-selected-text`: [light](go-app/15-real-window/html-email-add-from-selected-text-light.webp), [dark](go-app/15-real-window/html-email-add-from-selected-text-dark.webp)
- `html-email-end`: [light](go-app/15-real-window/html-email-end-light.webp), [dark](go-app/15-real-window/html-email-end-dark.webp)
- `html-email-found-words`: [light](go-app/15-real-window/html-email-found-words-light.webp), [dark](go-app/15-real-window/html-email-found-words-dark.webp)
- `html-email-images-hidden`: [light](go-app/15-real-window/html-email-images-hidden-light.webp), [dark](go-app/15-real-window/html-email-images-hidden-dark.webp)
- `html-email-inline-image-and-files`: [light](go-app/15-real-window/html-email-inline-image-and-files-light.webp), [dark](go-app/15-real-window/html-email-inline-image-and-files-dark.webp)
- `html-email-quote-folded`: [light](go-app/15-real-window/html-email-quote-folded-light.webp), [dark](go-app/15-real-window/html-email-quote-folded-dark.webp)
- `html-email-quote-open`: [light](go-app/15-real-window/html-email-quote-open-light.webp), [dark](go-app/15-real-window/html-email-quote-open-dark.webp)
- `html-email-selected-text`: [light](go-app/15-real-window/html-email-selected-text-light.webp), [dark](go-app/15-real-window/html-email-selected-text-dark.webp)
- `window-inbox`: [light](go-app/15-real-window/window-inbox-light.webp), [dark](go-app/15-real-window/window-inbox-dark.webp)
- `window-overview`: [light](go-app/15-real-window/window-overview-light.webp), [dark](go-app/15-real-window/window-overview-dark.webp)

### website

A stand-in answered for the payment service, and the licences and feature requests are made up.

- `account-menu`: [wide](website/account-menu-wide.webp)
- `download`: [wide](website/download-wide.webp), [narrow](website/download-narrow.webp)
- `download-started-mac`: [wide](website/download-started-mac-wide.webp), [narrow](website/download-started-mac-narrow.webp)
- `feature-requests-empty`: [wide](website/feature-requests-empty-wide.webp)
- `feature-requests-my-votes`: [wide](website/feature-requests-my-votes-wide.webp), [narrow](website/feature-requests-my-votes-narrow.webp)
- `feature-requests`: [wide](website/feature-requests-wide.webp), [narrow](website/feature-requests-narrow.webp)
- `feature-requests-new`: [wide](website/feature-requests-new-wide.webp), [narrow](website/feature-requests-new-narrow.webp)
- `feature-requests-new-similar`: [wide](website/feature-requests-new-similar-wide.webp), [narrow](website/feature-requests-new-similar-narrow.webp)
- `feature-requests-one-status`: [wide](website/feature-requests-one-status-wide.webp), [narrow](website/feature-requests-one-status-narrow.webp)
- `features`: [wide](website/features-wide.webp), [narrow](website/features-narrow.webp)
- `home`: [wide](website/home-wide.webp), [narrow](website/home-narrow.webp)
- `licences`: [wide](website/licences-wide.webp), [narrow](website/licences-narrow.webp)
- `licences-none-yet`: [wide](website/licences-none-yet-wide.webp), [narrow](website/licences-none-yet-narrow.webp)
- `page-not-found`: [wide](website/page-not-found-wide.webp), [narrow](website/page-not-found-narrow.webp)
- `pricing`: [wide](website/pricing-wide.webp), [narrow](website/pricing-narrow.webp)
- `privacy`: [wide](website/privacy-wide.webp), [narrow](website/privacy-narrow.webp)
- `sign-in-check-your-email`: [wide](website/sign-in-check-your-email-wide.webp), [narrow](website/sign-in-check-your-email-narrow.webp)
- `sign-in-link-expired`: [wide](website/sign-in-link-expired-wide.webp), [narrow](website/sign-in-link-expired-narrow.webp)
- `sign-in`: [wide](website/sign-in-wide.webp), [narrow](website/sign-in-narrow.webp)
- `sign-in-wrong-address`: [wide](website/sign-in-wrong-address-wide.webp), [narrow](website/sign-in-wrong-address-narrow.webp)
- `support`: [wide](website/support-wide.webp), [narrow](website/support-narrow.webp)
- `support-sent`: [wide](website/support-sent-wide.webp), [narrow](website/support-sent-narrow.webp)
- `support-signed-in`: [wide](website/support-signed-in-wide.webp), [narrow](website/support-signed-in-narrow.webp)
- `terms`: [wide](website/terms-wide.webp), [narrow](website/terms-narrow.webp)
- `thank-you`: [wide](website/thank-you-wide.webp), [narrow](website/thank-you-narrow.webp)
- `thank-you-payment-pending`: [wide](website/thank-you-payment-pending-wide.webp), [narrow](website/thank-you-payment-pending-narrow.webp)

## What could not be captured

Only on a Mac:

- The window's title bar with the close, minimise and zoom buttons, and how text looks with the Mac's own drawing.
- The Dock icon changing with the theme, the menu bar and opening `mailto:` links from other apps.
- Notifications, the permission question before them, and Keychain prompts.
- The Mac's file and save dialogs.

Needs a real account:

- The browser sign-in for Google, Microsoft, GitHub, Linear and Todoist, and GitHub's device code.
- A first sync with its progress, new mail arriving, and real sending. Sending and failed sending are staged.
- A Jira item's page and the choice of which step completes it.
- A reply really drafted by Claude Code or Codex. The finished draft is staged.
- Creem's checkout page, its receipt page and a declined card. They are Creem's own pages.

Not reachable from the cloud session:

- An HTML email after its remote images load. The email with images hidden, and one with an inline image, are here.
- The download page with a version number and file size, which come from GitHub. It shows the version without them.
- Bundles sorted by the downloaded model. The demo mail's bundles are here.
- The sign-in email. Its text is in `server/resources/views/mails/`.
- Movement: animations, scrolling and drag feedback are only still pictures.

## Problems seen in the Go app

Decide for each whether to fix it in the port. They were not changed here.

1. During the trial, the sidebar's "days left" row opens an empty page: `partsOf` in `go/screens/app.go` has no case
   for the licence page (`licence-during-trial-staged`).
2. In "Link an issue", long titles wrap and overlap (`conversation-link-an-issue`).
3. The message at the bottom keeps its old text when a second action happens while it shows
   (`conversation-invitation-declined`).
4. The to-do field drops the time: "Call Anna tomorrow 10 #Studio" becomes "Call Anna 10" with no time. ⌘K reads it
   correctly (`todo-added`).
5. At 560 and 480 px wide the toolbars are cut off and the sidebar stays open (`14-window-sizes`).
6. In the composer, after clicking a format button, typing does nothing until the text is clicked again. The Ctrl+B
   shortcut keeps typing. Seen on Linux, not checked on a Mac.
7. On the website, only the home page fits a phone. The other pages are wider than the screen (`-narrow`).

## Take the pictures again

```sh
cd go && SCRITTO_REFERENCE=/tmp/reference go test ./screens -run TestTakeReferenceScreenshots
```

This makes folders 01 to 14 as PNG. `15-real-window` was taken by hand in the app running in a virtual screen, and
the website with a browser on a local copy, as `server/README.md` describes.
