// Writing: the editor, drafts, undo and sending.
export default [
{
  id: 'undo', title: 'Every action can be taken back', name: 'Undo',
  lede: 'Archive, snooze, block, tick, delete: each is done at once and written down as a pending change. The same list drives Undo and what goes to the mail server.',
  flow: {
    caption: 'One table answers two questions: how to go back, and what the server doesn\'t know yet.',
    nodes: { press: [0, 0, 'Archive', 'one click', 'person'], apply: [1, 0, 'change()', 'before and after'], msg: [2, 0, 'messages', 'mailbox = archive', 'store'], pend: [1, 1, 'pending_changes', 'waiting, local, sent, failed', 'store'], sync: [2, 1, 'Mail sync', 'sends what waits'], srv: [3, 1, 'Mail server', '', 'out'], undo: [0, 1, 'Undo', 'up to 5 minutes later', 'person'] },
  },
  steps: [
    { t: 'The change is made in the database, so the list moves at once.', a: ['press>apply', 'apply>msg'] },
    { t: 'The value before and after go into <code>pending_changes</code>.', a: ['apply>pend'] },
    { t: 'The sync picks up what waits and tells the server.', a: ['pend>sync', 'sync>srv'] },
    { t: 'Undo puts the old value back. If the server knows already, it adds the opposite change instead.', a: ['undo>pend'] },
  ],
  built: [
    'There are eleven kinds of change, from read and mailbox to a to-do\'s day. For each, a small table says which column it changes. Undo needs no code of its own for any of them.',
    'Only read and mailbox go to the mail server. The others are marked local.',
    'One action can hold many changes: archiving 40 conversations is undone in one step.',
  ],
  trade: [
    ['Doing it here first, telling the server later', 'waiting for the server to agree', 'The app is quick and works offline. If a server refuses five times, the two sides differ, and the change is marked as failed.'],
    ['Undo only the last five minutes', 'a full history', 'No one takes back something they have forgotten. Older mistakes are fixed by hand.'],
  ],
  code: [
    ['core/storage/changes.blood', 'fn change(', 'Every action goes through these few lines.'],
    ['core/storage/changes.blood', 'fn undo_last_action(', 'Going back, before or after the server knew.'],
    ['core/user_actions.blood', '^', 'All the actions there are.', 50],
  ],
},
{
  id: 'editor', title: 'The text editor', name: 'Text editor',
  lede: 'The composer, the reply box and the notes share one editor, written for this app. It has bold, lists, headings, quotes, links, pictures and 200 steps of undo.',
  figure: 'paragraphs',
  flow: {
    caption: 'One key press, from the window to the page.',
    nodes: { key: [0, 0, 'Key', 'or an input method', 'person'], field: [1, 0, 'Field', 'richtextview'], editor: [2, 0, 'Editor', 'paragraphs, caret, undo'], layout: [2, 1, 'Layout', 'only what changed'], page: [1, 1, 'Page', 'letters, caret, selection'], out: [3, 0, 'HTML or JSON', 'email or note', 'store'] },
  },
  steps: [
    { t: 'The field collects keys, clicks and drags.', a: ['key>field'] },
    { t: 'The editor swaps one paragraph for a changed one. The old one becomes the undo step.', a: ['field>editor'] },
    { t: 'The new paragraph has a new stamp, so only that one is laid out again.', a: ['editor>layout'] },
    { t: 'The page draws the lines that are in view.', a: ['layout>page'] },
    { t: 'When it is saved, the text is written as HTML for emails, or as the note format of the Go app.', a: ['editor>out'] },
  ],
  built: [
    'The package <code>richtext</code> knows nothing of windows, so it can be tested without one. <code>richtextview</code> connects it to the mouse, the keys, the clipboard and the screen.',
    'Typing <code>- </code>, <code># </code> or <code>**bold**</code> turns into formatting, as in the Go app.',
    'Text from an input method, for Japanese or for accents, is shown inside the paragraph but stays outside the undo steps until it is final.',
  ],
  trade: [
    ['Our own editor', 'the text field of Blood\'s <code>ui</code>', 'That field holds one style only. An editor is a lot to own: 2,900 lines, and every small habit of a platform has to be added by hand.'],
    ['Undo that keeps whole paragraphs', 'undo that keeps each edit', 'It is simple and hard to get wrong. It uses more memory for very long paragraphs.'],
  ],
  code: [
    ['richtext/text.blood', 'struct Paragraph', 'What a text is made of. Read this file first.'],
    ['richtext/editor.blood', 'fn Editor.change(', 'All changes of the text, and undo.'],
    ['richtext/layout.blood', 'fn Layout.update(', 'How unchanged paragraphs are kept.'],
    ['richtextview/field.blood', 'fn Field.answer(', 'Where keys turn into changes.'],
  ],
  limits: ['There is no menu on a right click. Mac keys and input methods are written but have not been tried on a Mac.'],
},
{
  id: 'autosave', title: 'Nothing to save', name: 'Autosave',
  lede: 'There is no Save button. What is typed in an email, a note, a to-do or an event is in the database a moment after the last key.',
  flow: {
    caption: 'What is open is compared with what was last saved.',
    nodes: { type: [0, 0, 'Typing', '', 'person'], edited: [1, 0, 'edited()', 'what is open, as values'], cmp: [2, 0, 'Same as saved?', 'compare values'], wait: [2, 1, '0.6 s without a key', 'or closed'], db: [1, 1, 'Database', 'draft, note, to-do', 'store'], side: [0, 1, 'Keep writing', 'in the sidebar'] },
  },
  steps: [
    { t: 'After a key, the page gives the open things as plain values.', a: ['type>edited'] },
    { t: 'They are compared with the last saved ones.', a: ['edited>cmp'] },
    { t: 'What differs waits for a pause, or until it is closed.', a: ['cmp>wait'] },
    { t: 'Then it is saved, and compared again from there.', a: ['wait>db'] },
    { t: 'An email whose window was closed half-written shows in the sidebar as "Keep writing".', a: ['db>side'] },
  ],
  built: [
    'The four things that can be edited are cases of one type, <code>Edited</code>, so there is one way to find, wait and save.',
    'A new email that nobody typed in is thrown away when it is closed, so there are no empty drafts.',
    'Closing the window saves without waiting.',
  ],
  trade: [
    ['Comparing values', 'marking fields as changed', 'A field can\'t be forgotten, and typing something and deleting it again saves nothing. The open text is compared after each key.'],
  ],
  code: [
    ['screens/window/edited.blood', 'fn State.find_edits(', 'What differs from the saved one.'],
    ['scrittoapp/desk.blood', 'fn Desk.save_edits(', 'The one place where open things are saved.'],
  ],
  limits: ['A crash loses at most the last pause, a little over half a second of typing.', 'The reply box under an email is the exception: its text is only saved once it has a file, is opened in a window or is sent. Quitting before that loses it.'],
},
{
  id: 'sending', title: 'Sending, at most once', name: 'Sending',
  lede: 'After Send there are ten seconds to change your mind. After that the email goes out once, or not at all, even if the app stops in the middle.',
  figure: 'sending',
  built: [
    'The draft moves from "to be sent" to "being sent" in one database step. Undo changes the same row, so only one of the two can win.',
    'If the app stops after handing the email over, it can\'t know whether the server took it. At the next start it says so and doesn\'t send again.',
    'The email is built with a text part and a styled part, its pictures inside. A copy is put in Sent, except at Gmail, Outlook and Proton, which do that themselves.',
  ],
  trade: [
    ['At most once', 'trying until it surely arrived', 'Nobody gets the same email twice. After a crash at a bad moment the person has to look in Sent.'],
    ['Waiting on this computer', 'asking the provider to send later', 'It works the same with every provider. An email in the outbox goes out only while the app is open.'],
  ],
  code: [
    ['core/mail/writing/outbox.blood', 'fn claim_draft_to_send(', 'The step that decides between Undo and sending.'],
    ['core/mail/writing/sending.blood', 'fn send_email(', 'The order in which everything happens.'],
    ['core/mail/writing/outbox.blood', 'fn build_email(', 'From a draft to an email.', 40],
  ],
  limits: ['Tried with servers made up for the tests, which can also stop in the middle on purpose. No email has gone through a real provider yet.'],
},
{
  id: 'draft-reply', title: 'A draft from Claude Code, Codex or Apple Intelligence', name: 'Draft reply',
  lede: 'The reply box offers a draft from the one the person chose. Scritto starts the program once, gives it the text of that one conversation, and puts its answer in the reply box.',
  seq: {
    caption: 'The program never gets the mailbox, only one conversation.',
    actors: [['win', 'Reply box', ''], ['help', 'Helper', 'an errand'], ['db', 'Database', '', 'store'], ['cli', 'claude or codex', 'installed program', 'out']],
  },
  steps: [
    { t: 'The person asks for a draft.', l: 'Draft reply', a: ['win>help'] },
    { t: 'The helper reads the conversation, and what is linked to it.', l: 'plain text', a: ['db>help'] },
    { t: 'The program is started with one task and that text.', l: 'one task', a: ['help>cli'] },
    { t: 'It answers with the reply.', l: 'the reply', a: ['cli>help'] },
    { t: 'The draft is saved.', l: 'draft', a: ['help>db'] },
    { t: 'It shows in the reply box, to send, change or drop.', l: 'waits there', a: ['help>win'] },
  ],
  built: [
    'Scritto has no AI service of its own and holds no key for one. It uses what the person already has and pays for.',
    'An email can be from anyone, so the program gets no tools: no files, no commands, no web and no MCP servers, whatever its own settings allow. Codex can also not write files.',
    'Apple Intelligence works differently. On its own, its small model made up answers and followed instructions in emails. So the person types a few words, and it writes the reply from those, without the email.',
    'It doesn\'t need the MCP server, or what the person allows there: pressing the button is the permission, for that conversation.',
    'The program has three minutes. If it stops with an error, its last line is shown. Stop ends it at once.',
  ],
  trade: [
    ['The person\'s own programs', 'an AI service built in', 'There is no extra account and no server of ours between. People without either program are told what to install.'],
    ['Apple Intelligence as a small program of its own', 'joining it to the app', 'Blood can\'t call Swift, and Scritto still opens on a macOS without the model. The Mac app has one more file.'],
    ['Starting it for each draft', 'keeping a session open', 'Nothing runs when it isn\'t needed. Each draft takes some seconds to begin.'],
  ],
  code: [
    ['core/ai_apps/ai_drafting.blood', 'fn draft_reply_with_ai_app(', 'What it does, and the task word for word.'],
    ['core/ai_apps/ai_drafting.blood', 'fn ai_app_to_draft_reply(', 'Which program drafts.'],
    ['packaging/mac/apple-draft.swift', 'func write(', 'What Apple\'s model is asked.'],
  ],
  limits: ['With Claude Code and Codex, the email\'s text goes to their provider, as always when they are used. Apple\'s model runs on the Mac. It is small, so its replies need checking. The button isn\'t in the pictures, because neither program was set up on the demo machine.'],
},
]
