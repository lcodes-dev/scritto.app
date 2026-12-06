// ⌘K / Ctrl+K: every command in one searchable list. The commands for the
// open conversation only show while one is open, and come first.
import { Text, View } from "nsh";
import { Command, type CommandItem, Dialog } from "nsh/base";
import { promptForUpdate } from "nsh/updater";
import {
  addEvent,
  addRule,
  calendar,
  closeCommandPalette,
  commandPaletteIsOpen,
  conversation,
  goToPage,
  startNote,
  laterChoices,
  performAndClose,
  putConversationOff,
  showInboxOf,
} from "./store";
import { undoLastAction, writeEmail } from "./Composer";
import { Icon } from "./ui/Icon";

type PaletteCommand = CommandItem & { run: () => void };

function addEventInTheNextHour() {
  const nextHour = Math.min(new Date().getHours() + 1, 23);
  addEvent({ title: "New event", day: calendar().today, starts: `${String(nextHour).padStart(2, "0")}:00`, fromMessageId: null });
}

function paletteCommands(): PaletteCommand[] {
  const commands: PaletteCommand[] = [
    { id: "today", label: "Go to Today", group: "Go to", shortcut: "mod+1", run: () => goToPage("today") },
    { id: "inbox", label: "Go to Inbox", group: "Go to", shortcut: "mod+2", run: () => showInboxOf(null) },
    { id: "todo", label: "Go to To-do", group: "Go to", shortcut: "mod+3", run: () => goToPage("todo") },
    { id: "calendar", label: "Go to Calendar", group: "Go to", shortcut: "mod+4", run: () => goToPage("calendar") },
    { id: "notes", label: "Go to Notes", group: "Go to", shortcut: "mod+5", run: () => goToPage("notes") },
    { id: "new-note", label: "New note", keywords: ["write", "notes"], group: "Go to", run: () => startNote(null, "") },
    { id: "connections", label: "Connections", keywords: ["github", "jira", "linear", "todoist", "import"], group: "Go to", run: () => goToPage("connections") },
    {
      id: "later",
      label: "Go to Later",
      keywords: ["snoozed", "put off"],
      group: "Go to",
      shortcut: "mod+6",
      run: () => goToPage("later"),
    },
    { id: "add-account", label: "Add an account", group: "Go to", run: () => goToPage("addAccount") },
    { id: "rules", label: "Rules", keywords: ["filter", "automatic"], group: "Go to", run: () => goToPage("rules") },
    { id: "claudeCode", label: "Claude Code and Codex", keywords: ["mcp", "ai", "codex"], group: "Go to", run: () => goToPage("claudeCodeAndCodex") },
    { id: "blocked", label: "Blocked senders", keywords: ["unblock", "filter"], group: "Go to", run: () => goToPage("blockedSenders") },
    {
      id: "checkForUpdates",
      label: "Check for updates…",
      keywords: ["version", "new", "upgrade"],
      group: "Scritto",
      run: () => promptForUpdate(),
    },
    {
      id: "settings",
      label: "Settings",
      keywords: ["preferences", "mcp", "ai", "notifications"],
      group: "Go to",
      run: () => goToPage("settings"),
    },
    {
      id: "sender-addresses",
      label: "Sender addresses and signatures",
      keywords: ["alias", "signature", "from"],
      group: "Go to",
      run: () => goToPage("senderAddresses"),
    },
    { id: "write", label: "New message", keywords: ["write", "compose"], group: "Mail", shortcut: "c", run: () => writeEmail({ type: "new" }) },
    { id: "undo", label: "Undo", group: "Mail", shortcut: "mod+z", run: undoLastAction },
    { id: "new-todo", label: "New to-do", keywords: ["task"], group: "Plan", run: () => goToPage("todo") },
    { id: "new-event", label: "New event", keywords: ["meeting", "calendar"], group: "Plan", run: addEventInTheNextHour },
  ];
  const shown = conversation();
  if (!shown) return commands;

  const conversationId = shown.conversationId;
  const messageId = shown.shownMessage.messageId;
  const senderAddress = shown.shownMessage.senderAddress;
  commands.push(
    {
      id: "reply",
      label: "Reply",
      group: "This conversation",
      shortcut: "r",
      run: () => writeEmail({ type: "reply", messageId, toEveryone: false }),
    },
    {
      id: "reply-all",
      label: "Reply all",
      group: "This conversation",
      shortcut: "a",
      run: () => writeEmail({ type: "reply", messageId, toEveryone: true }),
    },
    {
      id: "forward",
      label: "Forward",
      group: "This conversation",
      shortcut: "f",
      run: () => writeEmail({ type: "forward", messageId }),
    },
  );
  if (shown.isInInbox) {
    commands.push({
      id: "archive",
      label: "Done (archive)",
      group: "This conversation",
      shortcut: "e",
      run: () => performAndClose({ type: "archiveConversation", conversationId }),
    });
    for (const choice of laterChoices("")) {
      commands.push({
        id: `later-${choice.name}`,
        label: `Later: ${choice.name}`,
        keywords: [choice.timeLabel, "snooze", "remind"],
        group: "This conversation",
        run: () => putConversationOff(conversationId, choice),
      });
    }
  }
  commands.push(
    {
      id: "unread",
      label: "Mark as unread",
      group: "This conversation",
      shortcut: "u",
      run: () => performAndClose({ type: "markConversationAsUnread", conversationId }),
    },
    {
      id: "trash",
      label: "Move to Trash",
      group: "This conversation",
      run: () => performAndClose({ type: "moveConversationToTrash", conversationId }),
    },
    {
      id: "rule-archive-sender",
      label: `Always archive mail from ${senderAddress}`,
      keywords: ["rule", "filter"],
      group: "This conversation",
      run: () => addRule({ field: "sender", contains: senderAddress, action: "archive" }),
    },
    {
      id: "block-sender",
      label: `Block ${senderAddress}`,
      group: "This conversation",
      run: () => performAndClose({ type: "blockSender", senderAddress }),
    },
  );
  const isAboutTheConversation = (command: PaletteCommand) => command.group === "This conversation";
  return [...commands.filter(isAboutTheConversation), ...commands.filter((command) => !isAboutTheConversation(command))];
}

export function CommandPalette() {
  const commands = () => paletteCommands();
  return (
    <Dialog
      open={commandPaletteIsOpen()}
      animation="fade"
      accessibilityLabel="Commands"
      onOpenChange={({ open }) => {
        if (!open) closeCommandPalette();
      }}
      style={{ justifyContent: "flex-start", paddingTop: 90 }}
    >
      <View class="w-[520px] self-center overflow-hidden rounded-xl border border-border bg-card shadow-lg">
        <Command
          items={commands()}
          autoFocus
          placeholder="Type a command"
          accessibilityLabel="Commands"
          searchBarClass="h-11 flex-row items-center gap-2 border-b border-border px-3"
          searchClass="flex-1 text-[14px] text-foreground placeholder:text-faint"
          searchPrefix={<Icon name="search" size={15} color="faint" />}
          listClass="max-h-[340px] p-1.5"
          groupClass="px-2 pb-1 pt-2 text-xs font-semibold text-faint"
          itemClass="h-8 flex-row items-center rounded-md px-2 focus:bg-selected"
          renderItem={(entry) => (
            <View class="w-[488px] flex-row items-center justify-between">
              <Text class="text-[13.5px] text-foreground">{entry.label}</Text>
              <If when={entry.shortcutLabel}>
                {(shortcut) => <Text class="text-xs text-faint">{shortcut()}</Text>}
              </If>
            </View>
          )}
          empty={<Text class="p-4 text-center text-[13px] text-muted-foreground">No command matches.</Text>}
          onSelect={({ id }) => {
            closeCommandPalette();
            commands()
              .find((command) => command.id === id)
              ?.run();
          }}
          onCancel={closeCommandPalette}
        />
      </View>
    </Dialog>
  );
}
