// How mail comes in, is sorted and is shown.
export default [
{
  id: 'sync', title: 'Keeping mail in step', name: 'Mail sync',
  lede: 'Each account has a task that holds one connection open to its server. It sends what the person did, then brings in what is new.',
  seq: {
    caption: 'One pass over an IMAP account, and the wait for the next.',
    actors: [['db', 'Database', 'this computer', 'store'], ['sync', 'Account\'s task', 'one connection'], ['srv', 'Mail server', 'IMAP', 'out']],
  },
  steps: [
    { t: 'Changes that wait are read first: archived, read, moved.', l: 'waiting changes', a: ['db>sync'] },
    { t: 'They go to the server, each tried at most five times.', l: 'move, mark as read', a: ['sync>srv'] },
    { t: 'The server says which folders changed since the last pass.', l: 'folder states', a: ['srv>sync'] },
    { t: 'First round: note which messages left a folder. Nothing is deleted here.', l: 'left the folder', a: ['sync>db'] },
    { t: 'Second round: bring in new messages, 200 headers and 25 whole emails at a time.', l: 'new emails', a: ['srv>sync'] },
    { t: 'Save each one, joined to its conversation.', l: 'save', a: ['sync>db'] },
    { t: 'Then wait: the server speaks up when mail arrives (IDLE), and Scritto looks in the inbox each minute in case it doesn\'t.', l: 'IDLE', a: ['sync>srv'] },
  ],
  built: [
    'Two rounds, because a message moved from one folder to another looks like one that vanished and one that is new. After both rounds it is recognised by its Message-ID and simply gets a new place.',
    'If the person asks for new mail during a long first download, the pass stops where it is, gets the inbox, and goes on.',
    'Fastmail speaks JMAP, a newer protocol that can answer "what changed since?" in one question, so it has its own shorter path.',
  ],
  trade: [
    ['Mail deleted on the server stays in Scritto', 'mirroring the server exactly', 'A provider or another app can\'t make mail disappear here. The two sides can differ, which may surprise some people.'],
    ['Waiting on IDLE', 'asking every minute', 'New mail shows at once. iCloud can go silent without a word, so the inbox alone is still checked each minute. Servers without IDLE are asked every two minutes.'],
    ['Waiting longer after each failure', 'trying again at once', 'From 30 seconds up to 15 minutes, so a broken server isn\'t hammered. Any action by the person ends the wait.'],
  ],
  code: [
    ['core/mail/syncing/account_sync.blood', 'fn keep_account_in_sync(', 'The life of an account: connect, sync, wait, try again.'],
    ['core/mail/syncing/mail_sync.blood', 'fn AccountSync.run(', 'One pass, in order.'],
    ['core/mail/syncing/jmap_sync.blood', 'fn sync_jmap_account(', 'The same for Fastmail.', 40],
  ],
  limits: ['Tried only with mail servers made up for the tests. No real provider has been reached yet.'],
},
{
  id: 'inbox-list', title: 'The list of conversations', name: 'Inbox list',
  lede: 'The list doesn\'t work out conversations while you scroll. A table already holds one finished row for each, kept right by the database itself.',
  flow: {
    caption: 'An email comes in, and the list is right before anybody reads it.',
    nodes: { mail: [0, 0, 'New email', 'Message-ID, References'], join: [1, 0, 'join_conversation', 'which one is it in?'], msgs: [2, 0, 'messages', 'one row an email', 'store'], conv: [2, 1, 'conversations', 'one row a conversation', 'store'], read: [1, 1, 'read_inbox_screen', '100 rows at a time'], page: [0, 1, 'Inbox', 'draws what is in view'] },
  },
  steps: [
    { t: 'The email names the messages it answers.', a: ['mail>join'] },
    { t: 'It joins their conversation. If it links two that were apart, they become one.', a: ['join>msgs'] },
    { t: 'Triggers in the database work out the conversation\'s row again: newest message, unread count, bundle, where it shows.', a: ['msgs>conv'] },
    { t: 'The list reads the first 100 rows straight from an index.', a: ['conv>read'] },
    { t: 'More rows are read when the person scrolls near the end.', a: ['read>page'] },
  ],
  built: [
    'Emails arrive in any order, often a reply before the original. The app remembers every Message-ID it has seen mentioned, so the order doesn\'t matter.',
    'The rules for which mail shows are written once, as views in the database. Every list, count and search uses the same rules.',
  ],
  trade: [
    ['A table filled by triggers', 'grouping emails on every read', 'Opening a large inbox takes one read of an index. Saving an email does more work, and the rules are in SQL, which is harder to step through.'],
    ['Joining only by message ids', 'also joining by subject', 'Two people who both write "Invoice" stay apart. A program that leaves the ids out starts a new conversation.'],
  ],
  code: [
    ['core/mail/syncing/mail_store.blood', 'fn join_conversation(', 'How emails find each other.'],
    ['core/mail/reading/inbox.blood', 'fn read_inbox_screen(', 'One query for the rows.'],
    ['core/mail/reading/inbox.blood', 'fn InboxQuery.for_filters(', 'How the view and the filters become SQL.', 44],
  ],
},
{
  id: 'search', title: 'Search and filters', name: 'Search',
  lede: 'Typing filters the list as you go. A few words can be tags, like <code>from:anna</code>, and a day typed in one of seven languages becomes a filter.',
  flow: {
    caption: 'What happens to <code>from:anna quote</code>.',
    nodes: { typed: [0, 0, 'Filter field', 'from:anna quote', 'person'], wait: [1, 0, '0.18 s pause', 'no key pressed'], tags: [2, 0, 'Tags', 'from is Anna'], words: [2, 1, 'Words', '"quote"*'], fts: [3, 1, 'Search index', 'FTS5', 'store'], sql: [3, 0, 'Inbox query', 'both conditions'] },
  },
  steps: [
    { t: 'Each key goes into the field at once.', a: ['typed>wait'] },
    { t: 'After a short pause, tags are taken out of the text.', a: ['wait>tags'] },
    { t: 'What is left is looked up in the full-text index. Each word may be only the start of one: "quot" finds "quote".', a: ['wait>words:v', 'words>fts'] },
    { t: 'Both become conditions of the same query that fills the list.', a: ['tags>sql', 'fts>sql'] },
  ],
  built: [
    'The index is part of SQLite, holds sender, subject and text without accents, and is updated with each email.',
    'There is one list with conditions, not a second page for results. That is why a filtered inbox keeps its days, bundles and buttons.',
  ],
  trade: [
    ['Every word must appear', 'ranking by how well it fits', 'Results are easy to predict and stay in order of time. There is no forgiveness for a typing mistake.'],
    ['An index on this computer', 'asking the mail server', 'It is quick and works offline. Mail that hasn\'t been downloaded yet can\'t be found.'],
  ],
  code: [
    ['core/mail/reading/inbox.blood', 'fn full_text_search(', 'Typed words as a question to the index.'],
    ['core/mail/reading/filter_tags.blood', '^', 'The tags and what each means.', 40],
    ['core/mail/reading/filter_dates.blood', '^', 'Days and periods in seven languages.', 34],
  ],
},
{
  id: 'bundles', title: 'Newsletters and notifications', name: 'Bundles',
  lede: 'Automatic mail is gathered in bundles. Headers decide first. What they leave open is read by a small language model that runs on this computer.',
  flow: {
    caption: 'The person\'s own decision always wins, and the model is asked last.',
    nodes: { mail: [0, 0, 'New email', ''], person: [1, 0, 'Decided before?', 'Move sender, or written to', 'person'], head: [2, 0, 'Headers', 'List-Unsubscribe, noreply'], model: [2, 1, 'Model', 'multilingual-e5-small'], bundle: [3, 0, 'Bundle', 'newsletters, notifications', 'store'], inbox: [3, 1, 'Inbox', 'mail from people', 'store'] },
  },
  steps: [
    { t: 'What the person chose for this sender is used. People they have written to stay in the inbox.', a: ['mail>person'] },
    { t: 'Otherwise the headers often tell: a mailing list or an automatic sender.', a: ['person>head', 'head>bundle'] },
    { t: 'If not, the model reads up to 256 tokens of it.', a: ['head>model'] },
    { t: 'It goes where the most similar examples are.', a: ['model>bundle:z', 'model>inbox'] },
  ],
  figure: 'meanings',
  built: [
    'The model turns a text into 384 numbers that stand for its meaning. The app holds 25 example emails: 8 newsletters, 9 notifications, 8 from people. A new email goes with the group whose average is closest. There is nothing to train.',
    'Running the model needed two new packages: <code>unigram</code>, which cuts text into tokens, and <code>onnx</code>, which does the calculations. On 43 texts in 12 languages they give the same answers as the Go app.',
    'The model is about 135 MB. It is downloaded once, on the first start, and its checksum is compared before use.',
  ],
  trade: [
    ['A model on this computer', 'a model at a provider', 'Mail never leaves the computer and nothing is paid per email. It costs 135 MB of disk and a less clever model.'],
    ['Our own code to run it', 'the usual ONNX library', 'There is no large library to ship. It knows only the operations this model uses. A 17-token text takes 35 ms, where the Go app took 210 ms on the same machine.'],
  ],
  code: [
    ['core/mail/sorting/mail_sorting.blood', 'fn guessed_bundle(', 'The headers, in eight lines.'],
    ['core/mail/sorting/bundle_model.blood', 'fn BundleModel.guess(', 'Which group is closest.'],
    ['core/mail/sorting/bundle_model.blood', 'fn BundleModel.meaning_of(', 'From text to numbers.'],
  ],
  limits: ['On the machine where the pictures were taken the app\'s own download didn\'t get through, so what they show comes from headers and the demo mail. The model was tested separately with the real file.'],
},
{
  id: 'new-senders', title: 'New senders and warnings', name: 'New senders',
  lede: 'Mail from someone who has never written before waits at the door. The person lets them in or blocks them, once.',
  flow: {
    caption: 'The PayPal email of the demo is a fake: its address is paypal-accounts.example.',
    nodes: { mail: [0, 0, 'First email', 'from this address'], known: [1, 0, 'Known?', 'written to, or decided'], wait: [2, 0, 'New senders', 'for 14 days'], inbox: [1, 1, 'Inbox', '', 'store'], block: [3, 0, 'Blocked', 'address or whole domain', 'store'], hint: [0, 1, 'Warnings', 'when it is opened'] },
  },
  steps: [
    { t: 'The app looks for an earlier decision or an email to this person.', a: ['mail>known'] },
    { t: 'Known people go straight to the inbox.', a: ['known>inbox'] },
    { t: 'Others wait to be let in. Colleagues of somebody known are marked "Same company".', a: ['known>wait'] },
    { t: 'Allow lets their mail in, and Block hides it from now on.', a: ['wait>inbox:v', 'wait>block'] },
    { t: 'Whoever it is from, an opened email is checked for signs of imitation.', a: ['mail>hint'] },
  ],
  built: [
    'The warnings are plain rules, each with a sentence that says what is odd: the name is a known brand but the address isn\'t, answers would go somewhere else, the name holds another address, or the sender\'s domain didn\'t vouch for it.',
    'A shared mail domain such as gmail.com doesn\'t count as a company.',
  ],
  trade: [
    ['Rules that say why', 'a score from a model', 'The person can judge the reason for themselves. Only 20 brands are known, and a careful fake that breaks no rule gets through.'],
    ['Waiting at most 14 days', 'waiting for ever', 'The queue stays short. An old sender that was never answered ends up treated like any other.'],
  ],
  code: [
    ['core/mail/reading/phishing_hints.blood', 'fn phishing_hints(', 'All the rules.'],
    ['core/mail/sorting/senders.blood', 'fn read_new_senders(', 'Who waits.'],
    ['core/mail/sorting/senders.blood', 'fn decide_about_sender(', 'What Allow and Block write down.'],
  ],
},
{
  id: 'email-renderer', title: 'Showing an email', name: 'Email renderer',
  lede: 'Emails are small web pages from the year 2000. The app has its own renderer for them, about 9,000 lines of Blood, instead of a browser.',
  flow: {
    caption: 'From the HTML in an email to boxes and words. Only the last two stages run again when the window gets wider.',
    nodes: { html: [0, 0, 'HTML', 'as it came', 'out'], tree: [1, 0, 'Parse', 'as browsers do'], clean: [2, 0, 'Clean', 'no scripts, no forms'], style: [3, 0, 'Style', 'the CSS emails use'], flow: [3, 1, 'Measure', 'each word once'], layout: [2, 1, 'Lay out', 'blocks, tables, lines'], colour: [1, 1, 'Recolour', 'the app\'s colours'], draw: [0, 1, 'Drawing', 'boxes, words, pictures'] },
  },
  steps: [
    { t: 'The parser follows the HTML standard, including its rules for broken pages.', a: ['html>tree'] },
    { t: 'Everything that could run or reach the network is taken out.', a: ['tree>clean'] },
    { t: 'Style sheets and old attributes such as <code>bgcolor</code> become one style for each element.', a: ['clean>style'] },
    { t: 'Text is cut where a line may end, and each piece is measured once.', a: ['style>flow'] },
    { t: 'Blocks, tables and lines get their places for this width.', a: ['flow>layout'] },
    { t: 'The colours are changed to fit the app.', a: ['layout>colour'] },
    { t: 'What comes out is a list of boxes, words and pictures with their places.', a: ['colour>draw'] },
  ],
  built: [
    'The parser is a port of Go\'s, about 5,000 of the 9,000 lines. The rest was written for the emails that exist: nested tables, fixed widths, buttons made of table cells.',
    'The package can do nothing but compute. Its description says <code>caps: []</code>, and the compiler refuses any code in it that would open a file or a connection.',
    'It was compared with Chromium, line by line. In the first set all 970 lines of text break at the same word. In a second, harder set 222 of 230 do.',
  ],
  trade: [
    ['Our own renderer', 'a web view, or a helper program that sends pictures', 'There is no browser to ship and nothing an email could attack through it. Every feature an email needs has to be written here.'],
    ['Giving up on extreme emails', 'laying out anything', 'Beyond 40,000 elements or 400 columns the text is shown plainly. A hostile email costs at most about a tenth of a second.'],
    ['Only the CSS that emails use', 'all of CSS', 'Floats, <code>text-indent</code> and right-to-left text are missing. An Arabic or Hebrew email won\'t look right.'],
  ],
  code: [
    ['emailpage/page.blood', 'fn laid_out(', 'The stages after cleaning, in one function.'],
    ['emailpage/clean.blood', 'fn clean(', 'What is taken out.'],
    ['emailpage/package.blood', '^', 'The package that can do nothing.'],
  ],
  limits: ['A newsletter takes about 3 ms to lay out. It hasn\'t been compared with Apple Mail\'s WebKit, or with emails from a real mailbox.'],
},
{
  id: 'email-colours', title: 'Emails in the app\'s colours', name: 'Email colours',
  lede: 'A white email in a dark window is a lamp in the face. The renderer gives emails the app\'s colours and leaves alone what a designer meant to stand out.',
  figure: 'colours',
  built: [
    'White and grey backgrounds go, so the email lies on the app\'s own card. Black and grey text becomes the theme\'s text or its muted text, depending on how strongly it stood out before.',
    'Coloured text keeps its hue and is only moved into a range of lightness that can be read. The figure above uses the same rule as the code.',
    'A coloured box under 120 points high, such as a button, keeps its colour and the text in it.',
  ],
  trade: [
    ['Changing the colours of every email', 'showing it as designed on a white sheet', 'It is calm and readable in every theme. A design that lives from its background loses it.'],
    ['One size limit for boxes', 'guessing what is a button', 'It is simple and nearly always right. A tall coloured banner turns plain.'],
  ],
  code: [
    ['emailpage/recolor.blood', 'fn recolored(', 'One walk over the tree. Each element hands down what is behind it.', 64],
    ['emailpage/recolor.blood', 'fn Color.within(', 'How a colour becomes readable.'],
  ],
},
{
  id: 'remote-pictures', title: 'Pictures from the internet', name: 'Remote pictures',
  lede: 'A picture in an email can tell its sender when and where it was opened. So none is loaded until the person asks.',
  flow: {
    caption: 'Pictures are fetched once and put into the email itself, so the renderer never touches the network.',
    nodes: { ask: [0, 0, 'Load pictures', 'or always for this sender', 'person'], find: [1, 0, 'Find addresses', 'at most 60'], web: [2, 0, 'PublicWeb', 'public addresses only'], net: [3, 0, 'Internet', '', 'out'], html: [1, 1, 'Email', 'pictures inside it'], page: [0, 1, 'Page', 'laid out again'] },
  },
  steps: [
    { t: 'The person asks, or has said "always" for this sender.', a: ['ask>find'] },
    { t: 'Six pictures at a time are fetched, up to 5 MB each.', a: ['find>web', 'web>net'] },
    { t: 'Each one replaces its address in the HTML.', a: ['web>html:v'] },
    { t: 'The email is laid out again with the real sizes.', a: ['html>page'] },
  ],
  built: [
    'Addresses of the home network are refused after the name is looked up. Otherwise an email could make the app call the router or a printer.',
    'Until then the picture\'s description shows in its place, such as "A desk by a window".',
  ],
  trade: [
    ['Asking first', 'loading everything, or through our own server', 'Opening an email tells nobody. Newsletters look bare at first, and there is no server of ours that would see what people read.'],
  ],
  code: [
    ['core/mail/reading/remote_pictures.blood', 'fn put_remote_pictures_in(', 'The whole feature.'],
    ['core/web/public_web.blood', 'const PUBLIC_INTERNET', 'The rule that keeps emails out of the home network.'],
  ],
},
{
  id: 'linked-items', title: 'Things linked to an email', name: 'Linked items',
  lede: 'To-dos, events and notes made from an email stay tied to it. They show above the conversation, and the email shows on them.',
  flow: {
    caption: 'The link is to a message, not to a conversation, so it survives when conversations are joined.',
    nodes: { mail: [0, 0, 'Email', 'or some words in it'], todo: [1, 0, 'To-do', 'from_message_id', 'store'], event: [1, 1, 'Event', 'from_message_id', 'store'], note: [2, 1, 'Note', 'linked to an event', 'store'], chips: [2, 0, 'Chips', 'above the conversation'] },
  },
  steps: [
    { t: 'A to-do, event or note made from an email remembers the message.', a: ['mail>todo', 'mail>event:v'] },
    { t: 'A note can also belong to an event.', a: ['event>note'] },
    { t: 'An open conversation asks for everything that points at one of its messages.', a: ['todo>chips', 'note>chips'] },
  ],
  built: [
    'When some words of an email are selected, the to-do gets them as its title and the words stay marked in the email.',
    'A back arrow leads from the opened item to where the person was. It keeps the last places and forgets them when the person goes somewhere else by themselves.',
  ],
  trade: [
    ['Links kept only on this computer', 'writing them into the mail server', 'Every provider works the same and nobody else can see them. They don\'t appear in another mail app.'],
  ],
  code: [
    ['core/todos/linked.blood', 'fn read_linked_to_conversation(', 'What shows above a conversation.'],
    ['core/todos/linked_passages.blood', 'fn title_from_passage(', 'How selected words become a title.'],
    ['screens/window/places.blood', 'fn State.remember_place(', 'The back arrow.'],
  ],
},
]
