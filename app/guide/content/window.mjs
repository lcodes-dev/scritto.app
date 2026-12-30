// How the window works: its state, how it gets data, and what goes on behind it.
export default [
{
  id: 'window', title: 'The window and its state', name: 'Window',
  lede: 'A window is one value, <code>State</code>, and one function that draws it. Nothing on a page keeps its own copy of anything.',
  flow: {
    caption: 'One turn of the window. A click never touches the database directly: it goes into a list that is worked off between two frames.',
    nodes: { person: [0, 0, 'Person', 'click, key, wheel', 'person'], on: [1, 0, 'on(msg)', 'changes the state'], state: [2, 0, 'State', 'page, open item, texts', 'store'], draw: [2, 1, 'draw(state)', 'makes the elements'], heard: [1, 1, 'heard', 'what still has to be done'], desk: [1, 2, 'Desk', 'reads and saves'], gpu: [2, 2, 'ui and wgpu', 'boxes and letters', 'out'] },
  },
  steps: [
    { t: 'A click or a key becomes a message, one of the cases of <code>Msg</code>.', a: ['person>on'] },
    { t: '<code>on</code> changes the state right away, so the window reacts in the same frame.', a: ['on>state'] },
    { t: 'What needs the database is also put in <code>heard</code>.', a: ['on>heard'] },
    { t: 'Between two frames, Desk works through <code>heard</code>.', a: ['heard>desk'] },
    { t: '<code>draw</code> builds the page again from the state, whatever changed.', a: ['state>draw'] },
    { t: '<code>ui</code> compares it with the last frame and draws on the graphics card. With nothing to do, no frame is drawn.', a: ['draw>gpu'] },
  ],
  built: [
    'The Go app is written with signals: each piece of a page subscribes to the values it shows. Blood\'s <code>ui</code> has a different idea, a plain state with a <code>draw</code> and an <code>on</code> function, so the pages were written anew with the Go pictures beside them instead of translated line by line.',
    'After a frame is laid out, <code>settle</code> does what needs real sizes: scrolling to the caret, measuring an email, placing a menu.',
    'Each email being written has a window of its own, with a <code>State</code> of its own. When it closes, it hands the main window what it leaves behind, such as "Undo" for a sent email.',
  ],
  trade: [
    ['One state for each window', 'signals per value, as in Go', 'Every picture of a page can be made from a value, which is how the comparison pictures are taken. The state type is long, and every page can see all of it.'],
    ['Keeping work out of <code>on</code>', 'asking the database from a click', 'The pages have no way to reach files or the network. It costs an extra step to follow when you read the code.'],
  ],
  code: [
    ['scrittoapp/windows.blood', 'fn turn_window(', 'One turn of a window. Every frame passes through these lines.'],
    ['screens/window/state.blood', 'struct State', 'Everything the window can show.'],
    ['screens/window/app.blood', 'fn draw(', 'Picks the page, then the things above it: menus, the palette, the text at the bottom.'],
  ],
  limits: ['Seen on Linux with a software graphics driver. How it feels on a Mac, with a trackpad and a fast screen, has not been tried. Nor have several windows in one program.'],
},
{
  id: 'desk', title: 'Joining the pages to the data', name: 'Desk',
  lede: 'Desk sits between the pages, which know nothing of the database, and <code>core</code>, which knows nothing of the window.',
  flow: {
    caption: 'Two connections to one database. The window reads through its own, so a long sync never makes it wait.',
    nodes: { page: [0, 0, 'Pages', 'heard, edited texts'], desk: [1, 0, 'Desk.turn', 'between two frames'], main: [2, 0, 'Connection', 'changes and loops', 'store'], loops: [3, 0, 'Background loops', 'mail, calendars'], news: [3, 1, 'News', 'a counter of changes'], reader: [1, 1, 'Reader', 'only for the pages', 'store'] },
  },
  steps: [
    { t: 'Desk takes what the person did.', a: ['page>desk'] },
    { t: 'It makes the change through the shared connection.', a: ['desk>main'] },
    { t: 'The loops write there too, when mail comes in.', a: ['loops>main'] },
    { t: 'Whoever changed something raises a counter.', a: ['loops>news'] },
    { t: 'When the counter moved, Desk reads the page again through its own reader.', a: ['news>reader', 'reader>desk'] },
  ],
  built: [
    'There is one rule instead of many events: something changed, so read what shows again. A page never has to know which change matters to it.',
    'That would be slow while thousands of emails arrive, so Desk rests after each read for four times as long as the read took. A burst of changes becomes a few reads, and at most a fifth of the time goes to reading.',
    'What the person is still typing wins: an open to-do, event or note is not replaced by the database\'s older version until it is saved.',
  ],
  trade: [
    ['Reading the whole page again', 'sending the changed rows to the page', 'No update can be forgotten. It relies on every page being quick to read, which the tables and indexes are made for.'],
    ['A second connection for reading', 'one connection with a lock', 'The window never waits for a loop. SQLite\'s write-ahead log makes it possible, and a page can be a moment behind.'],
  ],
  code: [
    ['scrittoapp/desk.blood', 'fn Desk.turn(', 'All the timing is here: pauses, resting, reading.'],
    ['scrittoapp/reading.blood', 'fn Desk.read(', 'What each page needs from the database.'],
    ['scrittoapp/presses/presses.blood', 'fn Desk.hear(', 'What each click does. Start here when a button does the wrong thing.'],
  ],
},
{
  id: 'loops', title: 'What goes on behind the window', name: 'Background loops',
  lede: 'Seven loops run beside the window for as long as it is open. They sleep until something changes or a time comes.',
  flow: {
    caption: 'All loops wait on the same counter. A change by the person wakes those that may have to send it.',
    nodes: { person: [0, 1, 'Person', 'archives, sends, edits', 'person'], news: [1, 1, 'News', 'two counters'], mail: [2, 0, 'Accounts', 'one task each'], outbox: [2, 1, 'Outbox', 'when Undo is over'], cal: [2, 2, 'Calendars, services', 'every 30 s, 5 min'], other: [1, 2, 'Logos, bundles, MCP', 'when needed'], db: [3, 1, 'Database', 'all results', 'store'] },
  },
  steps: [
    { t: 'A change by the person raises both counters.', a: ['person>news'] },
    { t: 'The loops wake up and look in the database for work of theirs.', a: ['news>mail:v', 'news>outbox', 'news>other'] },
    { t: 'What they bring in is written down and announced, but only on the counter that the window watches.', a: ['mail>db', 'outbox>db', 'cal>db'] },
  ],
  built: [
    'Two counters keep the loops from waking each other. New mail counts as a change for the window, not as work for the outbox.',
    'All loops are tasks inside one <code>scope</code>. When the window closes, the scope ends and each task is cancelled, so nothing is left running.',
    'A last small loop announces what time brings: a reminder that is due, mail that comes back from Later, midnight.',
  ],
  trade: [
    ['Loops that look for work in the database', 'a queue of jobs in memory', 'After a crash nothing is lost, because the work is still written down. Each loop asks the database a little more often than strictly needed.'],
    ['One counter for everything', 'a message for each kind of change', 'Very little to get wrong. A loop sometimes wakes, finds nothing and sleeps again.'],
  ],
  code: [
    ['core/background.blood', 'fn work_in_background(', 'The list of loops, in one screen of code.'],
    ['core/storage/news.blood', 'service News', 'The counters and how to wait on them.'],
  ],
},
{
  id: 'errands', title: 'Things that take long', name: 'Errands',
  lede: 'Signing in, merging a pull request or fetching pictures can take seconds. These are errands: the window hands them to one of four helpers and goes on.',
  seq: {
    caption: 'Merging a pull request. The window keeps drawing the whole time.',
    actors: [['win', 'Window', 'Desk'], ['ch', 'Two channels', 'errands, answers'], ['help', 'Helper', 'one of four tasks'], ['svc', 'GitHub', 'or another server', 'out']],
  },
  steps: [
    { t: 'The click becomes an <code>Errand</code> in a channel. The button shows that it is busy.', l: 'Merge', a: ['win>ch'] },
    { t: 'A free helper takes it.', l: 'takes it', a: ['ch>help'] },
    { t: 'It talks to the server and waits as long as needed.', l: 'request', a: ['help>svc'] },
    { t: 'The server answers, or the wait ends.', l: 'answer', a: ['svc>help'] },
    { t: 'The helper puts an <code>Answer</code> in the other channel.', l: 'WorkItemChanged', a: ['help>ch'] },
    { t: 'Between two frames the window takes it and shows it, or says in words what went wrong.', l: 'shows it', a: ['ch>win'] },
  ],
  built: [
    'The errands and their answers are two lists of cases, so the compiler points at every place that must deal with a new one.',
    'Four helpers, because a sign-in waits for the person in the browser for up to ten minutes and must not hold up the rest.',
  ],
  trade: [
    ['Four fixed helpers', 'a new task for each click', 'There is a known limit on what runs at once. A fifth long errand waits for its turn.'],
  ],
  code: [
    ['scrittoapp/errands.blood', 'enum Errand', 'Everything that counts as long.'],
    ['scrittoapp/errands.blood', 'fn Office.work(', 'What a helper does.'],
    ['scrittoapp/answers.blood', 'fn Desk.finish(', 'How each answer changes the window.', 40],
  ],
  limits: ['The items in the pictures come from the demo mailbox, whose GitHub items can\'t be changed. Real changes were tried against made-up servers only.'],
},
{
  id: 'database', title: 'Everything on this computer', name: 'Database',
  lede: 'Mail, to-dos, events and notes live in one SQLite file, and each raw email in its own file beside it. Without a network the app works as before.',
  flow: {
    caption: 'The profile folder. The database holds what the app asks often, the vault what it must never lose.',
    nodes: { sync: [0, 0, 'Mail sync', 'brings an email'], vault: [1, 0, 'Vault', 'the raw .eml file', 'store'], db: [1, 1, 'scritto.sqlite', 'rows and search index', 'store'], native: [2, 1, 'native', 'thin layer in C'], core: [3, 1, 'core', 'all the queries'], secrets: [2, 0, 'secrets.sealed', 'passwords, encrypted', 'store'] },
  },
  steps: [
    { t: 'The email is kept exactly as it came, as a file.', a: ['sync>vault'] },
    { t: 'What lists and search need goes into tables.', a: ['sync>db:v'] },
    { t: '<code>core</code> asks through a small layer over SQLite\'s own C code.', a: ['core>native', 'native>db'] },
  ],
  built: [
    'The tables are those of the Go app, made by the same 36 steps, so both apps understand the same kind of file. The Blood app still keeps its own profile and never opens the Go app\'s.',
    'A profile made by a newer version is refused, because an older one could damage it.',
    'SQLite is built from its C source inside the project, with full-text search and the write-ahead log switched on.',
  ],
  trade: [
    ['SQLite\'s C code', 'Blood\'s own <code>bsqlite</code>', 'The C library is among the best tested there are. <code>bsqlite</code> lacked features the app needs and had an open bug that could lose data.'],
    ['Copying every text that comes out', 'lending SQLite\'s memory', 'A compiler bug in Blood made lending unsafe. Copying costs a little time and memory and can go when the bug is fixed.'],
  ],
  code: [
    ['core/storage/database.blood', 'fn bring_schema_up_to_date(', 'How an older profile is brought up to date.'],
    ['native/sql.blood', 'fn Database.open(', 'Where Blood meets C. The other side is <code>native/sql.c</code>.'],
    ['core/storage/migrations.blood', 'const MIGRATIONS', 'The tables. The first step is the best map of the data.', 46],
  ],
  limits: ['The database file itself is not encrypted. It is as safe as the computer\'s own disk encryption makes it.'],
},
]
