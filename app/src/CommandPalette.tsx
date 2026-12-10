// ⌘K / Ctrl+K: quick capture and search. Typed words become a to-do, event or
// note ("call Anna tomorrow 10"), and find mail, to-dos and notes; the app's
// commands show below them. The commands for the open conversation come first.
import { computed, keymap, signal, Text, View } from "nsh";
import { Button as Pressable, Command, type CommandItem, Dialog } from "nsh/base";
import { promptForUpdate } from "nsh/updater";
import type { InboxRow } from "./core-types/InboxRow";
import type { QuickCapture } from "./core-types/QuickCapture";
import {
  addEvent,
  addRule,
  addTodo,
  addTodoWithTime,
  showConversation,
  showNote,
  showTodo,
  readMoreFoundMail,
  readQuickCapture,
  startTitledNote,
  calendar,
  closeCommandPalette,
  commandPaletteIsOpen,
  conversation,
  goToPage,
  startNote,
  laterChoices,
  performAndClose,
  putConversationOff,
  showAllMail,
  showInboxOf,
} from "./store";
import { undoLastAction, writeEmail } from "./Composer";
import { Avatar } from "./ui/Avatar";
import { Icon, type IconName } from "./ui/Icon";

type PaletteCommand = CommandItem & { run: () => void; detail?: string; timeLabel?: string; icon?: IconName; person?: string };

type CaptureKind = "todo" | "event" | "note";

const CAPTURE_KINDS: { kind: CaptureKind; label: string; icon: IconName }[] = [
  { kind: "todo", label: "To-do", icon: "todo" },
  { kind: "event", label: "Event", icon: "calendar" },
  { kind: "note", label: "Note", icon: "note" },
];

const SEARCH_AFTER_A_PAUSE_OF_MILLISECONDS = 200;
const SEE_MORE_MAIL = "mail-see-more";

const typed = signal("");
const typedWhenTypingPaused = signal("");
/** Found mail past the first few, added a page at a time by "See more". */
const moreFoundMail = signal<InboxRow[]>([]);
let searchTimer: ReturnType<typeof setTimeout> | undefined;

function rememberTyped(query: string) {
  typed.set(query);
  clearTimeout(searchTimer);
  searchTimer = setTimeout(() => {
    moreFoundMail.set([]);
    typedWhenTypingPaused.set(query);
  }, SEARCH_AFTER_A_PAUSE_OF_MILLISECONDS);
}

function showMoreFoundMail(capture: QuickCapture) {
  const alreadyShown = capture.mail.length + moreFoundMail().length;
  moreFoundMail.set([...moreFoundMail(), ...readMoreFoundMail(typedWhenTypingPaused(), alreadyShown)]);
}

const captureKind = signal<CaptureKind>("todo");

function closePalette() {
  clearTimeout(searchTimer);
  typed.set("");
  typedWhenTypingPaused.set("");
  moreFoundMail.set([]);
  captureKind.set("todo");
  closeCommandPalette();
}

/** Adds what was typed as the chosen kind; returns how to open it. */
function addCapture(capture: QuickCapture): () => void {
  const kind = captureKind();
  if (kind === "event") {
    const today = calendar().today;
    return () => addEvent({ title: capture.title, day: capture.day ?? today, starts: capture.time ?? "", fromMessageId: null });
  }
  if (kind === "note") {
    const noteId = startTitledNote(capture.title);
    return () => showNote(noteId);
  }
  if (capture.startsAt !== null) {
    const todoId = addTodoWithTime(capture.title, Number(capture.startsAt), null);
    return () => showTodo(todoId);
  }
  const todoId = addTodo({ typed: typed(), listId: null, fromMessageId: null, dueOn: null });
  return () => showTodo(todoId);
}

function addTypedAndClose(thenOpen: boolean) {
  if (!typed().trim()) return;
  const capture = readQuickCapture(typed());
  if (!capture.title) return;
  const open = addCapture(capture);
  closePalette();
  if (thenOpen) open();
}


function capturedFinds(capture: QuickCapture): PaletteCommand[] {
  const mail = [...capture.mail, ...moreFoundMail()];
  const notShownCount = capture.mailCount - mail.length;
  const seeMore: PaletteCommand[] =
    notShownCount > 0
      ? [
          {
            id: SEE_MORE_MAIL,
            label: "See more",
            detail: `${notShownCount} more`,
            icon: "chevronDown" as const,
            group: `Mail  ${capture.mailCount}`,
            run: () => showMoreFoundMail(capture),
          },
        ]
      : [];
  return [
    ...mail.map((row) => ({
      id: `mail-${row.conversationId}`,
      label: row.senderNames,
      detail: `${row.subject} · ${row.preview}`,
      timeLabel: row.timeLabel,
      person: row.senderNames,
      group: `Mail  ${capture.mailCount}`,
      run: () => showConversation(row.conversationId),
    })),
    ...seeMore,
    ...capture.todos.map((todo) => ({
      id: `todo-${todo.todoId}`,
      label: todo.title,
      timeLabel: todo.dueLabel,
      icon: "todo" as const,
      group: `To-do  ${capture.todos.length}`,
      run: () => showTodo(todo.todoId),
    })),
    ...capture.notes.map((note) => ({
      id: `note-${note.noteId}`,
      label: note.title,
      detail: note.preview,
      timeLabel: note.timeLabel,
      icon: "note" as const,
      group: `Notes  ${capture.notes.length}`,
      run: () => showNote(note.noteId),
    })),
  ];
}

function matchesTyped(command: PaletteCommand, words: string) {
  const lowered = words.trim().toLowerCase();
  return [command.label, ...(command.keywords ?? [])].some((text) => text.toLowerCase().includes(lowered));
}

function addEventInTheNextHour() {
  const nextHour = Math.min(new Date().getHours() + 1, 23);
  addEvent({ title: "New event", day: calendar().today, starts: `${String(nextHour).padStart(2, "0")}:00`, fromMessageId: null });
}

function paletteCommands(): PaletteCommand[] {
  const commands: PaletteCommand[] = [
    { id: "today", label: "Go to Today", group: "Go to", shortcut: "mod+1", run: () => goToPage("today") },
    { id: "inbox", label: "Go to Inbox", group: "Go to", shortcut: "mod+2", run: () => showInboxOf(null) },
    { id: "allMail", label: "Go to All mail", group: "Go to", run: () => showAllMail(null) },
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
  const capture = computed(() => (typedWhenTypingPaused().trim() ? readQuickCapture(typedWhenTypingPaused()) : null));
  const items = computed((): PaletteCommand[] => {
    const shown = capture();
    if (!shown) return paletteCommands();
    const captureItem: PaletteCommand[] = shown.title
      ? [{ id: "capture", label: shown.title, run: () => addTypedAndClose(false) }]
      : [];
    const commands = paletteCommands()
      .filter((command) => matchesTyped(command, typed()))
      .map((command) => ({ ...command, group: "Commands" }));
    return [...captureItem, ...capturedFinds(shown), ...commands];
  });
  return (
    <Dialog
      open={commandPaletteIsOpen()}
      animation="fade"
      accessibilityLabel="Search and add"
      onOpenChange={({ open }) => {
        if (!open) closePalette();
      }}
      style={{ justifyContent: "flex-start", paddingTop: 72 }}
    >
      <View class="w-[660px] self-center overflow-hidden rounded-2xl border border-border bg-card shadow-lg">
        <Command
          items={items()}
          filterable={false}
          onQueryChange={({ query }) => rememberTyped(query)}
          autoFocus
          placeholder="Search, or type a to-do like “call Anna tomorrow 10”"
          accessibilityLabel="Found and commands"
          searchAccessibilityLabel="Search or add"
          searchBarClass="h-14 flex-row items-center gap-3 border-b border-border px-5"
          searchClass="flex-1 text-[16px] text-foreground placeholder:text-faint"
          searchPrefix={<Icon name="search" size={17} color="faint" />}
          searchSuffix={<KeyCap label="esc" />}
          listClass="max-h-[480px] p-2"
          groupClass="px-3 pb-1.5 pt-3 text-[12.5px] font-semibold text-muted-foreground"
          itemClass="min-h-10 flex-row items-center rounded-lg px-3 focus:bg-hover"
          renderItem={(entry) => {
            const command = () => items().find((item) => item.id === entry.id);
            return (
              <If when={entry.id === "capture" ? capture() : null} else={<CommandRow entry={entry} command={command()} />}>
                {(shown) => <CaptureCard capture={shown()} />}
              </If>
            );
          }}
          empty={<Text class="p-5 text-center text-[13px] text-muted-foreground">Nothing matches.</Text>}
          footer={<PaletteFooter />}
          onSelect={({ id }) => {
            const chosen = items().find((command) => command.id === id);
            if (id !== "capture" && id !== SEE_MORE_MAIL) closePalette();
            chosen?.run();
          }}
          onCancel={closePalette}
        />
      </View>
    </Dialog>
  );
}

function CommandRow(props: { entry: { label: string; shortcutLabel?: string | null }; command?: PaletteCommand }) {
  return (
    <View class="w-[612px] flex-row items-center gap-3 py-1.5">
      <If when={props.command?.person}>{(person) => <Avatar name={person()} size={24} />}</If>
      <If when={props.command?.icon}>
        {(icon) => (
          <View class="size-6 items-center justify-center rounded-md bg-muted">
            <Icon name={icon()} size={14} color="muted-foreground" />
          </View>
        )}
      </If>
      <Text class="line-clamp-1 shrink-0 text-[14px] font-medium text-foreground">
        {props.entry.label}
      </Text>
      <Text class="line-clamp-1 flex-1 text-[13.5px] text-muted-foreground">
        {props.command?.detail ?? ""}
      </Text>
      <If when={props.command?.timeLabel || props.entry.shortcutLabel}>
        {(label) => <Text class="font-mono text-[12px] text-faint">{label()}</Text>}
      </If>
    </View>
  );
}

/** What the typed words would add: a to-do, an event or a note, with when it is. */
function CaptureCard(props: { capture: QuickCapture }) {
  const kind = () => CAPTURE_KINDS.find((choice) => choice.kind === captureKind())!;
  return (
    <View class="my-1 w-[612px] gap-3 rounded-xl border border-border bg-muted/40 p-4">
      <TabTogglesCaptureKind />
      <View class="flex-row items-start gap-3">
        <View class="size-9 items-center justify-center rounded-lg bg-primary-soft">
          <Icon name={kind().icon} size={17} color="primary-soft-foreground" />
        </View>
        <View class="flex-1 gap-1.5">
          <Text class="text-[16px] font-semibold text-foreground">{sentenceCase(props.capture.title)}</Text>
          <If when={props.capture.whenLabel}>
            {(whenLabel) => (
              <View class="flex-row items-center gap-1.5 self-start rounded-md border border-border bg-card px-2 py-0.5">
                <Icon name="calendar" size={13} color="muted-foreground" />
                <Text class="text-[12.5px] text-foreground">{whenLabel()}</Text>
              </View>
            )}
          </If>
          <If when={props.capture.calendarLabel}>
            {(calendarLabel) => <Text class="text-[12.5px] text-muted-foreground">{calendarLabel()}</Text>}
          </If>
        </View>
        <View class="flex-row rounded-lg bg-muted p-0.5">
          <Each of={CAPTURE_KINDS}>
            {(choice) => (
              <Pressable
                onPress={() => captureKind.set(choice().kind)}
                accessibilityLabel={choice().label}
                class={`h-7 flex-row items-center gap-1.5 rounded-md px-2.5 ${captureKind() === choice().kind ? "bg-card shadow-sm" : ""}`}
              >
                <Icon name={choice().icon} size={13} color={captureKind() === choice().kind ? "foreground" : "muted-foreground"} />
                <Text class={`text-[12.5px] ${captureKind() === choice().kind ? "font-medium text-foreground" : "text-muted-foreground"}`}>
                  {choice().label}
                </Text>
              </Pressable>
            )}
          </Each>
        </View>
      </View>
      <View class="flex-row items-center gap-2 border-t border-border pt-3">
        <Text class="flex-1 text-[12.5px] text-muted-foreground">Keep typing to change it, like “at 15”, “in 3 days” or “next week”</Text>
        <Pressable
          onPress={() => addTypedAndClose(true)}
          accessibilityLabel="Add and open"
          class="h-7 flex-row items-center gap-2 rounded-md border border-border bg-card px-2.5 hover:bg-hover"
        >
          <Text class="text-[12.5px] font-medium text-foreground">Add and open</Text>
          <KeyCap label={keymap.label("mod+enter")} />
        </Pressable>
        <Pressable
          onPress={() => addTypedAndClose(false)}
          accessibilityLabel={`Add ${kind().label.toLowerCase()}`}
          class="h-7 flex-row items-center gap-2 rounded-md bg-primary px-2.5 hover:opacity-90"
        >
          <Text class="text-[12.5px] font-semibold text-primary-foreground">{`Add ${kind().label.toLowerCase()}`}</Text>
        </Pressable>
      </View>
    </View>
  );
}

/** While the capture card shows: Tab picks the next kind, mod+Return adds and opens. */
function TabTogglesCaptureKind() {
  keymap.bind(
    "tab",
    () => {
      const next = (CAPTURE_KINDS.findIndex((choice) => choice.kind === captureKind()) + 1) % CAPTURE_KINDS.length;
      captureKind.set(CAPTURE_KINDS[next].kind);
    },
    { when: "always", overFocused: true },
  );
  keymap.bind("mod+enter", () => addTypedAndClose(true), { when: "always", overFocused: true });
  return null;
}

function PaletteFooter() {
  return (
    <View class="h-10 flex-row items-center gap-4 border-t border-border bg-muted/40 px-4">
      <View class="flex-1 flex-row items-center gap-1.5">
        <View class="size-1.5 rounded-full bg-ok" />
        <Text class="text-[12px] text-muted-foreground">Searched on this computer</Text>
      </View>
      <KeyHint keys="↑↓" label="Results" />
      <KeyHint keys="Tab" label="Type" />
      <KeyHint keys="↵" label="Add" />
      <KeyHint keys="esc" label="Close" />
    </View>
  );
}

function KeyHint(props: { keys: string; label: string }) {
  return (
    <View class="flex-row items-center gap-1.5">
      <KeyCap label={props.keys} />
      <Text class="text-[12px] text-muted-foreground">{props.label}</Text>
    </View>
  );
}

function KeyCap(props: { label: string }) {
  return (
    <View class="rounded border border-border bg-card px-1.5 py-px">
      <Text class="font-mono text-[11px] text-muted-foreground">{props.label}</Text>
    </View>
  );
}

function sentenceCase(text: string) {
  return text.charAt(0).toUpperCase() + text.slice(1);
}
