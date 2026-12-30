// Settings, sign-in and what talks to the outside.
export default [
{
  id: 'themes', title: 'Themes and the look', name: 'Themes',
  lede: 'Seven themes, each light and dark. Every colour in the app comes from one <code>Palette</code> of 38 colours. Paper, Sage, Harbour and Lilac are copied from the Go app. Blood, Git and Cutout are only here, and also have letters and shapes of their own.',
  flow: {
    caption: 'A colour is chosen by what it is for, never by its value.',
    nodes: { set: [0, 0, 'Theme', 'and light or dark', 'person'], pal: [1, 0, 'palette_of', '38 named colours'], look: [2, 0, 'Look', 'colours, fonts, width'], kit: [2, 1, 'kit', 'buttons, cards, fields'], email: [1, 1, 'Email renderer', 'the same colours'], page: [3, 0, 'Every page', ''] },
  },
  steps: [
    { t: 'The choice, or the system\'s own setting, picks a palette.', a: ['set>pal'] },
    { t: 'Every page gets it as part of its <code>Look</code>.', a: ['pal>look', 'look>page'] },
    { t: 'Shared pieces such as buttons take their colours from it.', a: ['look>kit'] },
    { t: 'Emails are recoloured with the same palette.', a: ['pal>email'] },
  ],
  built: [
    'The pages had to match pictures of the Go app, so distances and letter sizes were taken from those and compared pixel by pixel.',
    'Blood\'s <code>ui</code> mixes see-through colours the way light mixes. The Go app mixes their numbers. That made shades too strong in the dark, so the app mixes them itself, in one line called <code>tint</code>.',
    'Under 720 points of width the sidebar folds away.',
  ],
  trade: [
    ['Matching the Go app exactly', 'a fresh design for Blood', 'Differences show up as numbers, so mistakes were found early. The Blood app also inherits what one might do differently today.'],
  ],
  code: [
    ['screens/look/theme_colors.blood', 'struct Palette', 'The names of all colours.'],
    ['screens/controls/kit.blood', 'fn button_box(', 'How a button gets its look in each state.'],
    ['screens/controls/kit.blood', 'fn tint(', 'The one line that fixed the dark themes.'],
  ],
  limits: ['Some words in Settings still speak of macOS on Linux, as in the Go app.'],
},
{
  id: 'mcp', title: 'The door for Claude and Codex', name: 'MCP server',
  lede: 'Scritto can answer the Claude desktop app, Claude Code and Codex on the same computer through MCP, a common protocol for tools. It is off until the person switches it on.',
  seq: {
    caption: 'The programs talk to a small helper, which knows the port and the key.',
    actors: [['cli', 'Claude Code', 'or Codex', 'out'], ['bridge', 'scritto-mcp', 'small program'], ['srv', 'MCP server', '127.0.0.1'], ['db', 'Database', '', 'store']],
  },
  steps: [
    { t: 'The program starts <code>scritto-mcp</code> and writes a line of JSON to it.', l: 'JSON, one line', a: ['cli>bridge'] },
    { t: 'The helper reads the key from a file and passes the line on.', l: 'POST /mcp and key', a: ['bridge>srv'] },
    { t: 'The server checks where it comes from, the key and the size, then runs the tool.', l: 'one tool', a: ['srv>db'] },
    { t: 'The answer goes back the same way.', l: 'answer', a: ['srv>bridge'] },
    { t: 'The program gets a line of JSON.', l: 'JSON, one line', a: ['bridge>cli'] },
  ],
  built: [
    'It listens only on 127.0.0.1, so no other computer can reach it. Requests that come from a web page are refused, and the key is compared in constant time.',
    'This app uses port 47824 and the Go app 47823, so both can be open.',
    'What the programs did is listed for 30 days on the page.',
  ],
  trade: [
    ['A small helper program', 'giving each program the address and key', 'The setup command holds no secret, and the port can change. There is one more file to ship.'],
    ['Not adding itself to Claude Code and Codex', 'adding itself, as the Go app does', 'It would have replaced the Go app\'s entry on the same computer. For now the person adds it with a click or a command.'],
  ],
  code: [
    ['core/ai_apps/mcp_server.blood', 'fn refusal_of(', 'Who is turned away.'],
    ['core/ai_apps/mcp_server.blood', 'fn answer_mcp_message(', 'The protocol, as far as it is needed.'],
    ['scrittomcp/main.blood', 'fn main(', 'All of the helper program.'],
  ],
  limits: ['Tested with messages as these programs send them, not yet with the installed programs.'],
},
{
  id: 'ai-tools', title: 'What they may do', name: 'AI permissions',
  lede: 'Nine tools, each tied to a permission that is given per account. None of them can send an email.',
  flow: {
    caption: 'A permission is checked twice: when tools are listed and when one is used.',
    nodes: { app: [0, 0, 'Claude Code', '', 'out'], list: [1, 0, 'tools/list', 'only what is allowed'], call: [1, 1, 'tools/call', 'checked again'], acc: [2, 0, 'Permissions', 'by account', 'store'], read: [2, 1, 'Mail', 'allowed accounts only', 'store'], draft: [2, 2, 'Drafts', 'wait for the person', 'store'], person: [3, 2, 'Person', 'presses Send', 'person'] },
  },
  steps: [
    { t: 'The program sees only tools that are allowed for some account.', a: ['app>list', 'list>acc'] },
    { t: 'Each use is checked again, for the account of that email.', a: ['app>call:v', 'call>read'] },
    { t: 'What it writes becomes a draft.', a: ['call>draft:v'] },
    { t: 'Only the person sends it.', a: ['draft>person'] },
  ],
  built: [
    'The permissions are Read, Drafts, and To-dos and notes. Reading to-dos, notes and the calendar is one more switch, because those aren\'t tied to an account.',
    'They are only about MCP. The Draft reply button needs none of them.',
  ],
  trade: [
    ['No tool for sending', 'sending with a confirmation', 'An email could contain instructions meant for the program. Without a way to send, the harm stays small.'],
    ['Few tools with clear names', 'a tool for every function', 'Easier for a model to use well and easier for a person to allow.'],
  ],
  code: [
    ['core/ai_apps/ai_tools.blood', 'fn call_tool(', 'From a tool\'s name to what it does.'],
    ['core/ai_apps/ai_tools.blood', 'const AI_TOOLS', 'What the programs are told about each tool.', 26],
  ],
},
{
  id: 'sign-in', title: 'Signing in to Microsoft and Google Calendar', name: 'Sign-in',
  lede: 'The password is typed in the person\'s own browser, never in Scritto. The app gets a token that can be taken back.',
  seq: {
    caption: 'OAuth with PKCE. The code that comes back is worth nothing without a secret that never left the app.',
    actors: [['app', 'Scritto', ''], ['br', 'Browser', '', 'person'], ['prov', 'Microsoft', 'or Google', 'out'], ['sec', 'Secrets', '', 'store']],
  },
  steps: [
    { t: 'The app makes up a secret and opens the sign-in page with only its hash.', l: 'open with hash', a: ['app>br'] },
    { t: 'The person signs in there.', l: 'signs in', a: ['br>prov'] },
    { t: 'The provider sends the browser to a tiny server inside the app, with a code.', l: '127.0.0.1, code', a: ['br>app'] },
    { t: 'The app trades the code and the secret for tokens.', l: 'code and secret', a: ['app>prov'] },
    { t: 'It keeps the lasting one, and fetches short ones from then on.', l: 'refresh token', a: ['app>sec'] },
  ],
  built: [
    'The tiny server exists only during a sign-in, for ten minutes at most, on a free port. The app also checks a random word, so an answer to another sign-in isn\'t accepted.',
    'Gmail and iCloud want an app password, Fastmail a token and Proton its own bridge. For other providers the servers are looked up from the address.',
  ],
  trade: [
    ['The person\'s own browser', 'a sign-in page inside the app', 'Password managers and passkeys work, and nobody has to trust the app with a password. It means leaving the app for a moment.'],
  ],
  code: [
    ['core/web/browser_redirect.blood', 'fn code_from_browser(', 'The whole dance.'],
    ['core/web/browser_sign_in.blood', 'fn browser_provider(', 'What differs between providers.'],
    ['core/mail/accounts/mail_settings.blood', 'fn known_mail_settings(', 'Servers that needn\'t be looked up.'],
  ],
  limits: ['No sign-in to a real provider has been done from the Blood app. The app\'s keys for Google and the others are on the Mac.'],
},
{
  id: 'secrets', title: 'Where passwords are kept', name: 'Secrets',
  lede: 'Passwords and tokens are in one encrypted file. The key that opens it is the only thing in the system\'s keychain.',
  flow: {
    caption: 'One question to the keychain opens all of them.',
    nodes: { need: [0, 0, 'Sync needs', 'a password'], sec: [1, 0, 'Secrets', 'opened once'], kc: [2, 0, 'Keychain', 'one item, the key', 'out'], file: [2, 1, 'secrets.sealed', 'AES-GCM', 'store'] },
  },
  steps: [
    { t: 'A loop asks for the password of an account.', a: ['need>sec'] },
    { t: 'The first time, the key is read from the keychain.', a: ['sec>kc'] },
    { t: 'It opens the file. After that the answers come from memory.', a: ['kc>file'] },
  ],
  built: [
    'macOS asks for permission when a new build of an app reads a keychain item. With an item for each account it asked again and again. With one, it asks at most once.',
    'On Linux the keychain is the Secret Service, which GNOME, KDE and KeePassXC provide.',
    'The Blood app\'s item has another name than the Go app\'s, so neither can disturb the other.',
  ],
  trade: [
    ['One file with one key', 'a keychain item for each account', 'Fewer questions from the system. If the keychain item is lost, every account has to sign in again.'],
  ],
  code: [
    ['core/storage/secrets.blood', 'layer Secrets.Sealed', 'Saving, reading and removing.'],
    ['core/storage/secrets.blood', 'fn OpenedSecrets.write(', 'How the file is sealed.'],
  ],
  limits: ['The Mac keychain part is written but was never built or tried.'],
},
{
  id: 'licence', title: 'Trial and licence', name: 'Licence',
  lede: 'Scritto opens at once and counts down seven days. After them only a licence key opens it. The app checks its licence by itself, offline. Copies that people build themselves never ask.',
  seq: {
    caption: 'A licence key becomes a signed code. The app holds only the key to check it.',
    actors: [['app', 'Scritto', ''], ['srv', 'Licence server', 'signs codes', 'out'], ['db', 'settings', '', 'store']],
  },
  steps: [
    { t: 'The app sends the licence key, and a hash that stands for this computer.', l: 'computer, key', a: ['app>srv'] },
    { t: 'It gets a code: who it is for, which computer, until when, and a signature.', l: 'signed code', a: ['srv>app'] },
    { t: 'The signature is checked and the code is kept.', l: 'keep', a: ['app>db'] },
    { t: 'At each start the kept code is checked again, without the network.', l: 'check', a: ['db>app'] },
    { t: 'Each time the app opens it asks once for a new code, in the background. A refund turns the licence off; another year or Lifetime comes in.', l: 'key, computer', a: ['app>srv'] },
  ],
  built: [
    'The trial starts by itself on the first start, without a server. In the background the app asks the server for this computer\'s trial, so a reinstall gives the same days back. If the server can\'t be reached, it asks again the next time the app opens and nobody notices.',
    'The signature is Ed25519. Nobody can make a code without the private key, which is only on the server.',
    'The latest time ever seen is kept, so turning the clock back doesn\'t lengthen the trial.',
    'Only the ready-made app is built with the key that checks codes. A copy without it never asks for a licence and never calls the server.',
  ],
  trade: [
    ['A trial that starts by itself', 'a button that asks the server first', 'Scritto opens at once, also offline. Who deletes the app\'s data and stays offline gets another seven days.'],
    ['Checking offline', 'waiting for the server at each start', 'The app works on a plane and if the server is gone. A licence that was refunded keeps working until the app is opened with a connection.'],
  ],
  code: [
    ['core/licence.blood', 'fn grant_of(', 'What makes a code valid.'],
    ['core/licence.blood', 'fn read_licence_screen(', 'What opens Scritto.'],
    ['core/licence.blood', 'fn trial_end(', 'When the trial is over.'],
    ['core/licence.blood', 'fn look_after_licence(', 'When the server is asked.'],
    ['core/licence.blood', 'fn refresh_licence(', 'What a refund or another year changes.'],
  ],
  limits: ['The Blood app was never pointed at the real licence server.'],
},
{
  id: 'tls', title: 'Secure connections', name: 'TLS',
  lede: 'Mail, calendars and every web service are reached through OpenSSL, which is compiled into the app.',
  flow: {
    caption: 'What happens before the first command is sent.',
    nodes: { sync: [0, 0, 'Sync or sending', ''], conn: [1, 0, 'connection', 'one deadline'], tls: [2, 0, 'OpenSSL', 'TLS 1.2 and 1.3'], srv: [3, 0, 'Server', 'mail or web', 'out'], cert: [2, 1, 'Certificate', 'name, issuer, dates'], err: [1, 1, 'Error', 'in plain words'] },
  },
  steps: [
    { t: 'A loop opens a connection with a time limit for every wait.', a: ['sync>conn'] },
    { t: 'TLS starts at once, or after STARTTLS.', a: ['conn>tls', 'tls>srv'] },
    { t: 'OpenSSL checks the server\'s certificate against those the computer trusts.', a: ['tls>cert'] },
    { t: 'Anything wrong ends the connection with a sentence a person can act on.', a: ['cert>err'] },
  ],
  built: [
    'The first version used Blood\'s own TLS. It was replaced on 28 December, when selling Scritto came closer.',
    'The layer to OpenSSL is about 320 lines of C and 140 of Blood. It copies everything that crosses, so neither side keeps an address of the other\'s memory.',
    'A server on this computer, such as Proton\'s bridge, is reached without TLS, because the traffic never leaves the machine.',
  ],
  trade: [
    ['OpenSSL inside the app', 'Blood\'s own TLS', 'OpenSSL has been examined for decades. Blood\'s makers call theirs unaudited, and its tests list 21 bad certificate chains that it accepts. The price: each OpenSSL security fix means a new Scritto.'],
    ['Also TLS 1.2', 'only 1.3', 'Mail.ru, Rackspace and sending through OVH stop at 1.2. Only its ciphers with forward secrecy are allowed.'],
  ],
  code: [
    ['connection/connection.blood', 'enum Error', 'Everything that can go wrong.'],
    ['connection/connection.blood', 'fn Error.explained(', 'And how it is told.'],
    ['connection/connection.blood', 'fn open(', 'Trying each address within one deadline.'],
    ['openssl/tls.blood', 'fn Trust.open(', 'Where Blood hands over to OpenSSL.'],
    ['web/client.blood', 'layer Client(', 'The same connections, for websites and services.'],
  ],
  limits: ['Tried on Linux and the Mac, and Gmail, Outlook and iCloud answered. Signing in and syncing over OpenSSL are still to try.', 'The layer between Blood and OpenSSL is new, and nobody independent has checked it.'],
},
{
  id: 'desktop', title: 'Fitting into the desktop', name: 'Desktop',
  lede: 'File dialogs, notifications, the clipboard, dropped files and links from other apps: Blood\'s <code>ui</code> lacked much of this on Linux, so the app carries its own copy.',
  flow: {
    caption: 'On Linux all of these go through D-Bus, the system\'s own message line.',
    nodes: { app: [0, 1, 'Scritto', 'asks a service'], ui: [1, 1, 'app/ui', 'our copy'], bus: [2, 1, 'D-Bus', '', 'out'], files: [3, 0, 'File dialogs', 'desktop portal', 'out'], note: [3, 1, 'Notifications', '', 'out'], one: [3, 2, 'One Scritto', 'links go to it', 'out'], win: [1, 0, 'Wayland or X11', 'clipboard, drops', 'out'] },
  },
  steps: [
    { t: 'Pages ask for a file or show a notification without knowing the system.', a: ['app>ui'] },
    { t: 'The clipboard and dropped files come through the window system.', a: ['ui>win'] },
    { t: 'The rest are messages to other programs of the desktop.', a: ['ui>bus', 'bus>files:v', 'bus>note', 'bus>one:v'] },
  ],
  built: [
    'The copy came in as it was, in a commit of its own, so one command shows everything that was changed since. A guide says how to move to a newer Blood.',
    'It also gained fallback fonts, for emoji and for Chinese, Japanese and Korean, since a font rarely has them all.',
    'A second start of the app hands its link to the first one and stops.',
  ],
  trade: [
    ['Our own copy of <code>ui</code>', 'waiting for Blood to add it', 'Blood takes no changes from outside. The price is about 51,000 lines to carry along and to bring up to date.'],
  ],
  code: [
    ['ui/README.md', '^', 'What was changed and how to update.', 24],
    ['scrittoapp/outside.blood', 'fn do_ask(', 'What the window asks the desktop for.'],
    ['ui/desktop/linux/instance_linux.c', '^', 'One Scritto at a time.', 34],
  ],
  limits: ['The Mac versions of all this were written in the cloud and never built. They are the first thing to check on a Mac.'],
},
{
  id: 'checks', title: 'How we know it is right', name: 'Checks',
  lede: 'The Go app is the answer sheet. Its answers, its pictures and its demo mail were written down, and the Blood app has to give the same.',
  flow: {
    caption: 'Three ways of comparing, none of which needs a real mailbox.',
    nodes: { go: [0, 1, 'Go app', 'the reference', 'out'], ans: [1, 0, 'Answers', 'thousands, in files', 'store'], pic: [1, 1, 'Pictures', 'of every page', 'store'], fake: [1, 2, 'Made-up servers', 'mail, calendar, web'], blood: [2, 1, 'Blood app', ''], res: [3, 1, 'Differences', 'numbers and pictures'] },
  },
  steps: [
    { t: 'The Go code is asked and its answers are saved: 160 whole emails, 2,500 typed dates and more.', a: ['go>ans:v', 'ans>blood'] },
    { t: 'Each page is drawn with the same data and laid over the Go picture.', a: ['go>pic', 'pic>blood'] },
    { t: 'Made-up servers play the other side of sync and sending, also when things go wrong.', a: ['fake>blood'] },
    { t: 'What differs is a failed test, or a share of the pixels.', a: ['blood>res'] },
  ],
  built: [
    'The pages differ from the Go pictures in 0.4 to 3.7 percent of the pixels, most of it at the edges of letters.',
    'It worked in both directions. The port found mistakes in the Go app too, such as a crash on some attachments, and they were fixed there.',
    'A demo build fills the app with 2,000 made-up emails. All pictures in this guide come from it. The normal app has none of it.',
  ],
  trade: [
    ['The Go app as the measure', 'writing down what is right from scratch', 'Hundreds of small decisions came along for free. Where Go is wrong, the port is wrong in the same way until somebody notices.'],
  ],
  code: [
    ['answers/package.blood', '^', 'How the answers are recorded.'],
    ['scrittoapp/pictures.py', 'def draw(', 'How a page is drawn and compared with an earlier picture.'],
    ['scrittoapp/desk_tests.blood', 'fn TestWindow.open(', 'Tests press buttons in a window without a screen.'],
  ],
  limits: ['None of this replaces a real mailbox and a real Mac. Neither has been tried yet.'],
},
]
