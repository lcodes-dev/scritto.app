// Planning: the overview, to-dos, the calendar, notes and capture.
export default [
{
  id: 'overview', title: 'What needs you today', name: 'Overview',
  lede: 'The first page gathers mail, to-dos, reminders and new senders in one list. Each thing shows once, in the first place where it fits.',
  flow: {
    caption: 'Each source is one question to the database.',
    nodes: { a: [0, 0, 'Not sent, signed out', 'problems first', 'store'], b: [0, 1, 'New senders', 'last 14 days', 'store'], c: [0, 2, 'Mail', 'to reply, to read, back', 'store'], d: [0, 3, 'To-dos, reminders', 'due or overdue', 'store'], screen: [1.25, 1.5, 'read_today_screen', 'one value'], page: [2.5, 1, 'Overview', 'Now, Tomorrow, later'], count: [2.5, 2, 'Counts', 'sidebar and greeting'] },
  },
  steps: [
    { t: 'Eight questions are asked, one after the other, from the window\'s own reader. A conversation that is "To reply" isn\'t listed again under "To read".', a: ['a>screen:z', 'b>screen:z', 'c>screen:z', 'd>screen:z'] },
    { t: 'The page puts the rows under Now, Tomorrow and the days after.', a: ['screen>page:z'] },
    { t: 'The same value gives the count, so it always matches the list.', a: ['screen>count:z'] },
  ],
  built: [
    '"To reply" is more than unread mail. It is mail the person read, in a conversation they had written in, where the last word is somebody else\'s.',
    'Items from GitHub or Jira that are more than a week overdue stay on the To-do page, so an old backlog doesn\'t bury the day.',
  ],
  trade: [
    ['Working it out each time', 'keeping a list of "things to do"', 'Nothing can go stale. Eight questions run at each change, each limited to 20 rows.'],
  ],
  code: [
    ['core/today.blood', 'fn read_today_screen(', 'The whole page as one value.'],
    ['core/today.blood', 'fn read_mail_that_needs_you(', 'What counts as needing a reply.'],
    ['screens/up_next.blood', 'fn up_next(', 'How the list is drawn.'],
  ],
},
{
  id: 'agenda', title: 'Meetings found in mail', name: 'Agenda',
  lede: 'An invitation in an email shows with a dashed line until a calendar has it. One click adds it, or answers the organizer.',
  flow: {
    caption: 'From an email with a calendar file to an answer the organizer\'s calendar understands.',
    nodes: { mail: [0, 0, 'Email', 'with a calendar file'], inv: [1, 0, 'invitations', 'who, when, where', 'store'], agenda: [2, 0, 'Agenda', 'dashed until added'], ev: [2, 1, 'events', 'in a calendar', 'store'], out: [3, 0, 'Outbox', 'the answer, by email'], org: [3, 1, 'Organizer', '', 'out'] },
  },
  steps: [
    { t: 'When mail is saved, calendar files in it are read.', a: ['mail>inv'] },
    { t: 'An invitation shows if no calendar has the event and no newer email changed or cancelled it.', a: ['inv>agenda'] },
    { t: 'Add or Accept puts it in a calendar.', a: ['agenda>ev'] },
    { t: 'The answer goes out as an email in the standard format, from the address that was invited.', a: ['agenda>out', 'out>org'] },
  ],
  built: [
    'The same meeting can come by email and through the calendar server. It is recognised by its id, by the email it came from, or by the same title and time.',
    'A meeting link in the text, such as Google Meet or Zoom, becomes the Join button.',
  ],
  trade: [
    ['Answering by email', 'answering through each calendar service', 'It works with any organizer and any provider. A few services show such an answer only as an email.'],
  ],
  code: [
    ['core/calendar/invitations.blood', 'const NOT_IN_A_CALENDAR_YET', 'When an invitation stops showing.'],
    ['core/calendar/invitations.blood', 'fn answer_invitation(', 'Accept, Maybe and Decline.'],
  ],
  limits: ['No answer has been sent to a real calendar service from the Blood app.'],
},
{
  id: 'typed-dates', title: 'To-dos typed as you think', name: 'Typed to-dos',
  lede: '"Call Anna tomorrow 10 #work" becomes a to-do called "Call Anna", tomorrow at ten, in the list Work. It understands seven languages.',
  flow: {
    caption: 'How "Call Anna tomorrow 10 #work" is read. What is understood is taken out, and what is left is the title.',
    nodes: { t: [0, 0, 'Typed text', 'one line', 'person'], day: [1, 0, 'Day', 'tomorrow'], time: [2, 0, 'Time', '10:00'], list: [2, 1, 'List', '#work'], title: [1, 1, 'Title', 'Call Anna'], db: [0, 1, 'todos', '', 'store'] },
  },
  steps: [
    { t: 'The words are compared, without accents and capitals, with those for days.', a: ['t>day'] },
    { t: 'The same is done for times and spans, such as "in 3 days" or "alle 15".', a: ['day>time'] },
    { t: 'A word with # is the list.', a: ['time>list'] },
    { t: 'What nobody claimed stays as the title.', a: ['list>title'] },
    { t: 'The to-do is saved with a day, a reminder and a list.', a: ['title>db'] },
  ],
  built: [
    'Seven languages are tried at once, English, Italian, French, German, Spanish, Portuguese and Dutch, because people mix them.',
    'The Go app was asked for 2,500 typed dates and wrote down its answers. The Blood code gives the same ones.',
    'A to-do can have steps, a text, a reminder and the email it came from. "Block time" makes an event of it.',
  ],
  trade: [
    ['Lists of words', 'a language model', 'The result is instant, the same every time and easy to test. Unusual ways to say a date aren\'t understood and stay in the title.'],
  ],
  code: [
    ['core/text/typed_dates.blood', 'fn read_typed_when(', 'Day first, then time.'],
    ['core/text/typed_dates.blood', 'const TODAY_WORDS', 'The words in all languages follow from here.', 12],
    ['core/todos/todo_changes.blood', 'fn read_typed_todo(', 'Adds the list.'],
  ],
},
{
  id: 'connections', title: 'Items from GitHub, Jira, Linear, Todoist', name: 'Connections',
  lede: 'Open items assigned to the person show among their to-dos. Every five minutes the list is made to match the service.',
  flow: {
    caption: 'What waits here is sent before anything is read, so a tick made offline isn\'t undone by the answer.',
    nodes: { todo: [0, 0, 'To-dos', 'yours and imported', 'store'], loop: [1, 0, 'sync_connection', 'every 5 minutes'], api: [2, 0, 'service_api', 'one shape for four'], svc: [3, 0, 'GitHub and others', '', 'out'], keep: [1, 1, 'keep_imported_todos', 'match by id'] },
  },
  steps: [
    { t: 'Ticks and comments that wait are picked up.', a: ['todo>loop'] },
    { t: 'They are sent to the service.', a: ['loop>api', 'api>svc'] },
    { t: 'Then the open items are read.', a: ['svc>api', 'api>loop'] },
    { t: 'New ones are added, known ones updated, and those no longer open are ticked off.', a: ['loop>keep', 'keep>todo'] },
  ],
  built: [
    'Each service has a file that turns its answer into the same <code>ImportedItem</code>. The rest of the app doesn\'t know which service an item is from.',
    'A day that the person gave an item stays, unless the service sets one.',
  ],
  trade: [
    ['Asking every five minutes', 'being told by the service', 'It needs no server of ours to receive messages. A change can take five minutes to show.'],
    ['Only open items assigned to you', 'whole projects', 'It stays a to-do list. For everything else there is a button that opens the service.'],
  ],
  code: [
    ['core/connections/connections.blood', 'fn sync_connection(', 'One pass for one service.'],
    ['core/connections/connections.blood', 'fn keep_imported_todos(', 'Making the two lists match.'],
    ['core/connections/github_items.blood', '^', 'One service from close by.', 40],
  ],
  limits: ['Tried with made-up answers of the services. Signing in to the real ones needs the app\'s keys, which are on the Mac.'],
},
{
  id: 'work-item', title: 'A pull request as a conversation', name: 'Item page',
  lede: 'Issues and pull requests open inside the app, laid out like an email conversation, with a box to comment and buttons to close or merge.',
  flow: {
    caption: 'The page is read live. The last copy stands in when the service can\'t be reached.',
    nodes: { open: [0, 0, 'Open item', '', 'person'], read: [1, 0, 'read_work_item', 'an errand'], svc: [2, 0, 'Service', '', 'out'], copy: [2, 1, 'work_item_copies', 'the last one seen', 'store'], page: [1, 1, 'Item page', 'texts as emails'], com: [0, 1, 'Comment', 'sent, or waits', 'person'] },
  },
  steps: [
    { t: 'The page asks for the item while the rest of the window goes on.', a: ['open>read'] },
    { t: 'It comes from the service.', a: ['read>svc'] },
    { t: 'A copy is kept. Without a connection that copy is shown, and the page says from when it is.', a: ['svc>copy'] },
    { t: 'Description and comments are drawn by the email renderer.', a: ['copy>page'] },
    { t: 'A comment is sent at once, or waits and shows as waiting.', a: ['com>page'] },
  ],
  built: [
    'The texts are Markdown. They are turned into HTML and go through the same cleaning and layout as an email, so there is one way to draw formatted text.',
    'Merging shows only the ways that the repository allows. Jira asks which step means done, once, and remembers it.',
  ],
  trade: [
    ['Showing the talk, not the code', 'a full review page', 'The page stays small. "See the changes on GitHub" leads to the rest.'],
  ],
  code: [
    ['core/connections/work_items.blood', 'fn read_work_item(', 'Live, or the saved copy.'],
    ['core/connections/work_items.blood', 'fn comment_on_work_item(', 'A comment that may have to wait.'],
    ['screens/controls/markdown.blood', 'fn markdown_page(', 'Markdown drawn as an email.'],
  ],
},
{
  id: 'calendar', title: 'The calendar', name: 'Calendar',
  lede: 'Week and month views show events from CalDAV calendars such as iCloud, Fastmail and Google, together with to-dos and reminders.',
  seq: {
    caption: 'One sync pass. If an event was changed on both sides, the server\'s version wins.',
    actors: [['db', 'events', 'this computer', 'store'], ['sync', 'Calendar sync', 'every 30 seconds'], ['srv', 'Calendar server', 'CalDAV', 'out']],
  },
  steps: [
    { t: 'Events changed here are picked up first. Deleted ones wait until Undo is over.', l: 'needs_upload', a: ['db>sync'] },
    { t: 'Each is sent with the version it was based on (its ETag).', l: 'PUT, If-Match', a: ['sync>srv'] },
    { t: 'If the server has a newer version it refuses, and that one is read in the next step.', l: 'saved, or 412', a: ['srv>sync'] },
    { t: 'Events from a year back to two years ahead are read.', l: 'REPORT', a: ['srv>sync'] },
    { t: 'They replace what was there.', l: 'save', a: ['sync>db'] },
  ],
  built: [
    'The original text of an event is kept, and a change rewrites only the lines it is about. What the app doesn\'t understand is sent back untouched.',
    'Repeating events are stored once, with their rule. Their days are worked out when a week is shown.',
    'In the grid, events that overlap share the width. A click or a drag over free time makes a new one.',
  ],
  trade: [
    ['The server wins a conflict', 'asking the person which to keep', 'It needs no dialog. A change made here in the same minutes as one elsewhere is lost, but an event deleted here is always deleted there.'],
    ['Common repeat rules only', 'all of the standard', 'Daily to yearly with weekdays, counts and ends work. An event with a rarer rule shows only its first time.'],
  ],
  code: [
    ['core/calendar/calendar_sync.blood', 'fn sync_calendar_account(', 'One pass.'],
    ['caldav/calendars.blood', 'fn save_event(', 'The condition that prevents overwriting.'],
    ['core/calendar/repeats.blood', 'fn RepeatingEvent.starts_between(', 'The days of a repeating event.'],
    ['screens/calendar/calendar_grid.blood', 'fn week_grid(', 'Drawing the week.'],
  ],
  limits: ['Tried with a calendar server made up for the tests. iCloud, Fastmail and Google have not been reached yet.'],
},
{
  id: 'notes', title: 'Notes whose lines are to-dos', name: 'Notes',
  lede: 'A checkbox in a note, or a line that starts with "TODO:", is a real to-do. Ticking it in either place ticks it in both.',
  flow: {
    caption: 'Every save compares the note\'s lines with the to-dos they had.',
    nodes: { note: [0, 0, 'Note', 'saved after a pause'], lines: [1, 0, 'To-do lines', 'box, or TODO:'], same: [2, 0, 'Same title?', 'keeps its to-do'], next: [2, 1, 'Changed line', 'renames the next one'], rest: [1, 1, 'Left over', 'added or removed'], todos: [3, 0, 'todos', 'on the To-do page', 'store'] },
  },
  steps: [
    { t: 'The lines that are to-dos are found in the text.', a: ['note>lines'] },
    { t: 'A line with the same title keeps its to-do, wherever it moved.', a: ['lines>same', 'same>todos'] },
    { t: 'A line that changed takes the next to-do nobody claimed and renames it, so its day and reminder stay.', a: ['same>next'] },
    { t: 'Lines left over get a new to-do. To-dos left over go.', a: ['next>rest'] },
  ],
  built: [
    'The note is one document, saved in the format of the Go app. A separate plain copy is kept for search and lists.',
    'Ticking on the To-do page changes the box in the note\'s document.',
    'A note can belong to an event, and joining a meeting can open one.',
  ],
  trade: [
    ['Matching by title and order', 'a hidden id in every line', 'Text can be cut, pasted and rewritten freely. If two lines are changed and swapped in one save, their to-dos can be mixed up.'],
  ],
  code: [
    ['core/todos/notes.blood', 'fn make_todos_match_lines(', 'The matching, in three passes.'],
    ['core/todos/notes.blood', 'fn save_note(', 'What a save does.'],
  ],
},
{
  id: 'capture', title: 'One field for everything', name: 'Capture',
  lede: 'Ctrl+K, or ⌘K on a Mac, opens a field that searches, goes to pages and adds things. It shows what it understood while you type.',
  flow: {
    caption: 'The same text is read in three ways at once.',
    nodes: { t: [0, 1, 'call Anna tomorrow 10', '', 'person'], when: [1, 0, 'A new thing', 'title, day, time'], find: [1, 1, 'Something to find', '"Call Anna"'], cmd: [1, 2, 'A command', 'pages and actions'], busy: [2, 0, 'Calendar', 'free or busy then', 'store'], res: [2, 1, 'Mail, to-dos, notes', 'three of each', 'store'], list: [3, 1, 'The list', 'arrow keys and Enter'] },
  },
  steps: [
    { t: 'The date is read as in the to-do field.', a: ['t>when:v'] },
    { t: 'The calendar says whether that half hour is free.', a: ['when>busy'] },
    { t: 'The words left are searched in mail, to-dos and notes.', a: ['t>find', 'find>res'] },
    { t: 'Pages and actions with these words are offered too.', a: ['t>cmd:v'] },
    { t: 'All become rows of one list.', a: ['busy>list', 'res>list', 'cmd>list'] },
  ],
  built: [
    'The search runs 0.18 seconds after the last key. Commands are matched at once, since they need no database.',
    'Tab switches between to-do, event and note without touching the text.',
  ],
  trade: [
    ['One field for finding and adding', 'two fields', 'There is one key to remember. A search that looks like a date also offers to add something, which most people ignore.'],
  ],
  code: [
    ['core/todos/quick_capture.blood', 'fn read_quick_capture(', 'Everything the field finds out.'],
    ['screens/command_palette.blood', 'fn palette_rows(', 'How the rows are put together.'],
  ],
},
]
