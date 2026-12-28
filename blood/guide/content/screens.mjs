// The pictures of the app, and the parts that can be clicked on them: [part, x, y, width, height] in the window's points.
// The window is 1280 by 860. The pictures were taken with the demo mailbox, in Scritto's Paper theme.

export const WINDOW = { width: 1280, height: 860 }

// The sidebar works as in the app: it goes to another page.
export const SIDEBAR = [
  ['overview', 'Overview', 11, 101, 197, 30],
  ['inbox', 'Inbox', 11, 135, 197, 30],
  ['todo', 'To-do', 11, 169, 197, 30],
  ['calendar', 'Calendar', 11, 203, 197, 30],
  ['notes', 'Notes', 11, 237, 197, 30],
  ['composer', 'New email', 176, 55, 32, 32],
  ['palette', 'Capture or go to', 11, 55, 157, 32],
  ['themes', 'Settings', 11, 783, 197, 30],
]

const ACCOUNTS = [['sync', 11, 292, 197, 90], ['database', 11, 820, 197, 26]]

export const SCREENS = [
  { id: 'overview', name: 'Overview', sidebar: true, spots: [['overview', 241, 85, 678, 80], ['new-senders', 249, 170, 662, 212], ['typed-dates', 249, 440, 662, 104], ['connections', 249, 548, 662, 50], ['agenda', 937, 85, 318, 643], ['bundles', 937, 747, 318, 112], ...ACCOUNTS] },
  { id: 'inbox', name: 'Inbox', sidebar: true, spots: [['search', 351, 79, 558, 35], ['bundles', 351, 153, 798, 122], ['new-senders', 351, 293, 798, 46], ['inbox-list', 351, 391, 798, 398], ['undo', 681, 802, 139, 38], ...ACCOUNTS] },
  { id: 'email', name: 'An email', sidebar: true, spots: [['remote-pictures', 468, 298, 154, 19], ['email-renderer', 468, 434, 542, 104], ['email-colours', 468, 540, 138, 40], ['bundles', 900, 160, 238, 28], ['undo', 1012, 16, 146, 24]] },
  { id: 'reply', name: 'Reply', sidebar: true, spots: [['linked-items', 351, 145, 797, 24], ['email-renderer', 363, 252, 420, 130], ['editor', 351, 513, 798, 88], ['draft-reply', 351, 412, 280, 30], ['sending', 960, 657, 178, 30]] },
  // Its window is 680 by 620, at 480, 120.
  { id: 'composer', name: 'Composer', sidebar: true, spots: [['autosave', 490, 150, 594, 114], ['editor', 490, 334, 640, 176], ['desktop', 724, 274, 58, 25], ['sending', 490, 697, 178, 36]] },
  { id: 'todo', name: 'To-do', sidebar: true, spots: [['typed-dates', 351, 81, 798, 41], ['notes', 397, 450, 744, 124], ['linked-items', 392, 588, 380, 24], ['connections', 351, 828, 420, 31], ['autosave', 397, 390, 744, 28]] },
  { id: 'item', name: 'GitHub item', sidebar: true, spots: [['connections', 422, 86, 400, 132], ['work-item', 423, 240, 654, 334], ['errands', 951, 14, 313, 28]] },
  { id: 'calendar', name: 'Calendar', sidebar: true, spots: [['calendar', 414, 434, 288, 190], ['agenda', 270, 795, 142, 64], ['typed-dates', 416, 303, 140, 22], ['window', 778, 18, 478, 29]] },
  { id: 'notes', name: 'Notes', sidebar: true, spots: [['editor', 636, 195, 234, 29], ['linked-items', 375, 236, 442, 26], ['notes', 375, 427, 600, 112], ['autosave', 375, 588, 92, 20]] },
  { id: 'palette', name: 'Capture', sidebar: true, spots: [['capture', 321, 82, 640, 226], ['search', 321, 320, 640, 290]] },
  { id: 'senders', name: 'New senders', sidebar: true, spots: [['new-senders', 351, 109, 798, 205], ['undo', 351, 367, 798, 270]] },
  { id: 'agents', name: 'Claude Code', sidebar: true, spots: [['mcp', 351, 111, 798, 232], ['ai-tools', 351, 396, 798, 266]] },
  { id: 'themes', name: 'Settings', sidebar: true, spots: [['desktop', 351, 94, 798, 56], ['new-senders', 351, 299, 798, 94], ['themes', 351, 446, 798, 412]] },
  { id: 'add-mail', name: 'First start', spots: [['licence', 709, 66, 182, 32], ['sign-in', 391, 334, 498, 112], ['secrets', 391, 450, 498, 108], ['tls', 391, 620, 498, 54], ['checks', 391, 748, 498, 60]] },
  { id: 'start', name: 'Trial over', spots: [['licence', 236, 210, 808, 100]] },
]
