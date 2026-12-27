// The parts that can't be seen in the window, and how they hang together. Each box opens a part.
export const MAP = {
  caption: 'What the app is made of. Each box opens the part it names, and an arrow goes from what asks to what is asked. The window and the loops meet only in the database. The checks stand beside the app.',
  nodes: {
    renderer: [0, 0, 'Email renderer', 'HTML into boxes', 'email-renderer'],
    screens: [1, 0, 'Window', 'draws the state', 'window'],
    desk: [2, 0, 'Desk', 'joins window and data', 'desk'],
    errands: [3, 0, 'Errands', 'what takes long', 'errands'],
    editor: [0, 1, 'Text editor', 'email, reply, notes', 'editor'],
    desktop: [1, 1, 'Desktop layer', 'files, clipboard, alerts', 'desktop'],
    database: [2, 1, 'Database', 'SQLite, two connections', 'database'],
    loops: [3, 1, 'Background loops', 'seven of them', 'loops'],
    model: [1, 2, 'Bundle model', 'runs on this computer', 'bundles'],
    mcp: [2, 2, 'MCP server', 'for Claude and Codex', 'mcp'],
    sync: [3, 2, 'Mail sync', 'one task an account', 'sync'],
    checks: [0, 3, 'Checks against Go', 'answers and pictures', 'checks'],
    secrets: [2, 3, 'Secrets', 'one keychain item', 'secrets'],
    tls: [3, 3, 'Connections', 'Blood\'s own TLS 1.3', 'tls'],
  },
  arrows: ['screens>renderer', 'screens>editor:z', 'screens>desktop', 'screens>desk', 'desk>errands', 'desk>database', 'loops>database', 'loops>sync', 'model>database:z', 'mcp>database', 'sync>secrets:z', 'sync>tls'],
}
