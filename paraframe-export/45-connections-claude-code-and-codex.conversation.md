# Paraframe conversation: Connections: Claude Code and Codex (frame:gr99v7td1m)

### person

The person asked: "Design the Claude Code and Codex connection". Context from our conversation: Scritto will run a local MCP server (e.g. `scritto mcp`) that the Claude Code and Codex CLIs connect to, on Linux (including Omarchy), macOS and Windows. The user sets it up once from the terminal (roughly `claude mcp add scritto -- scritto mcp` and `codex mcp add scritto -- scritto mcp`), then asks Claude or Codex to do things, and the results (reply drafts, to-dos, notes) land in Scritto for review. What we said this screen should cover: the server's on/off and status (connected, last used), the setup command to copy for each CLI, permissions (which mail accounts it can see; read mail, read to-dos and notes, create drafts, create to-dos and notes; sending off by default so nothing goes out without review), a plain activity log of what it did ("Drafted a reply to Marco Rossi", "Added 2 to-dos from Q4 budget thread") with undo where it makes sense, and disconnecting in one click. It lives in the app's Connections area: work from frame:2f2iq6uwwe.

### designer

I've designed the Claude Code and Codex page inside Connections. From top to bottom:

- **Server card:** an on/off switch for the local server and its status, plus each tool's connection and when it was last used.
- **Setup:** the command for each tool with a Copy button.
- **Permissions:** which mail accounts they can see and what they're allowed to do. Sending is off by default, so nothing goes out until you send it yourself.
- **Activity log:** what they did, with Review and Undo where it makes sense.
- **Disconnect:** one button at the bottom.

The main Connections screen doesn't list this connection yet.

### person

Bring what you just changed here to the other frames on the board that share it, so they stay consistent.

### designer

The main Connections screen now lists Claude Code and Codex as a third connection, with Manage and Disconnect buttons and its draft, to-do and send switches. The Connections count in the sidebar now reads 3 on that screen and on the 26 redesign frames.

I left the other captured frames at 2, since they're copies of the real product as it is now. If you want them to match too, I can change them.

### person

yes match them

### designer

The Connections count in the sidebar now reads 3 on all the captured frames that have it in their sidebar, 40 in all. Six don't, so there was nothing to change: both Licence screens, Add your mail, and the narrow Today, Inbox and Conversation windows.

### person

please do a design review aimed at simplifying the ux. The functionality looks a bit unrefined and complex and can maybe be simplified overall

### designer

The review is ready. Together, the first three changes cut the page from five sections to three, with roughly half as many controls. Suggestion 2's instructions to the designer ended up muddled and may retitle the server card "On this computer". If that title looks wrong, ask for another approach on that one.

### paraframe

Changed Keep one way to turn it off, off to the side: The switch, two Disconnect buttons and the Disconnect card all did nearly the same thing.

### paraframe

Changed Fold setup into the tool rows, off to the side: Both tools were already set up, yet their setup commands took up a whole section.

### paraframe

Changed Show only changes in Activity, off to the side: Searches and blocked attempts made the log read like a debug trace, so I took them out.

### paraframe

Changed Shorten the intro to one sentence, off to the side: The intro used to explain the server before saying what you get from it.

### paraframe

Changed Use sentence-case section labels, off to the side: The section labels were set in small, widely spaced capitals, unlike the rest of the app.

### paraframe

Changed Cut permissions down to four choices, off to the side: Before, one set of permissions covered every account.

