// What the app shows right now. The Rust core owns all mail state: this file
// keeps the screens it last read, sends user actions to it, and reads the
// screens on display again whenever the core says something changed.
import { Notifications, Picker, setColorScheme, setTheme, signal } from "nsh";
import path from "path";
import process from "process";
import { Core } from "scritto-native";
import type { ActionResult } from "./core-types/ActionResult";
import type { ActivityRow } from "./core-types/ActivityRow";
import type { AiPermission } from "./core-types/AiPermission";
import type { CalendarScreen } from "./core-types/CalendarScreen";
import type { CalendarView } from "./core-types/CalendarView";
import type { ClaudeCodeAndCodexScreen } from "./core-types/ClaudeCodeAndCodexScreen";
import type { ConnectionsScreen } from "./core-types/ConnectionsScreen";
import type { ConversationScreen } from "./core-types/ConversationScreen";
import type { ShownMessage } from "./core-types/ShownMessage";
import type { DraftChanges } from "./core-types/DraftChanges";
import type { DraftScreen } from "./core-types/DraftScreen";
import type { DueNotification } from "./core-types/DueNotification";
import type { EventChanges } from "./core-types/EventChanges";
import type { EventDetail } from "./core-types/EventDetail";
import type { FilterChoices } from "./core-types/FilterChoices";
import type { InboxFilters } from "./core-types/InboxFilters";
import type { InboxScreen } from "./core-types/InboxScreen";
import type { LaterChoice } from "./core-types/LaterChoice";
import type { LicenceScreen } from "./core-types/LicenceScreen";
import type { NewCalendarAccount } from "./core-types/NewCalendarAccount";
import type { NewConnection } from "./core-types/NewConnection";
import type { NewDraft } from "./core-types/NewDraft";
import type { ReplySenders } from "./core-types/ReplySenders";
import type { NewEvent } from "./core-types/NewEvent";
import type { NewPasswordAccount } from "./core-types/NewPasswordAccount";
import type { NewTodo } from "./core-types/NewTodo";
import type { QuickCapture } from "./core-types/QuickCapture";
import type { InboxRow } from "./core-types/InboxRow";
import type { NoteDetail } from "./core-types/NoteDetail";
import type { NotesScreen } from "./core-types/NotesScreen";
import type { NewRule } from "./core-types/NewRule";
import type { RulesScreen } from "./core-types/RulesScreen";
import type { SettingsScreen } from "./core-types/SettingsScreen";
import type { SenderAddress } from "./core-types/SenderAddress";
import type { SenderAddressesScreen } from "./core-types/SenderAddressesScreen";
import type { SidebarScreen } from "./core-types/SidebarScreen";
import type { TodayScreen } from "./core-types/TodayScreen";
import type { TodoChanges } from "./core-types/TodoChanges";
import type { TodoDetail } from "./core-types/TodoDetail";
import type { TodoScreen } from "./core-types/TodoScreen";
import type { TypedTodo } from "./core-types/TypedTodo";
import type { UnsubscribeResult } from "./core-types/UnsubscribeResult";
import type { UserAction } from "./core-types/UserAction";
import { THEMES } from "./themes";

export type Page =
  | "today"
  | "newSenders"
  | "inbox"
  | "later"
  | "todo"
  | "calendar"
  | "notes"
  | "connections"
  | "claudeCodeAndCodex"
  | "addAccount"
  | "senderAddresses"
  | "rules"
  | "blockedSenders"
  | "settings"
  | "licence"
  | "archivedAccount";

/** What narrows the Inbox down, the page aside (Inbox or Later). */
export type ChosenFilters = Partial<Omit<InboxFilters, "view">>;

const INBOX_ROWS_PER_READ = 100;

Core.openProfile(process.dataDir ? path.join(process.dataDir, "profile") : null);

const licenceScreen = signal(Core.readLicenceScreen() as LicenceScreen);
const accountsExist = signal(Core.hasAccounts() as boolean);
const currentPage = signal<Page>("today");
const chosenFilters = signal<ChosenFilters>({});
const shownArchivedAccountId = signal<string | null>(null);
const sidebarScreen = signal(readSidebarScreen());
const todayScreen = signal(readTodayScreen());
const inboxScreen = signal(readInboxScreen(0, INBOX_ROWS_PER_READ));
const openConversation = signal<ConversationScreen | null>(null);
/** The conversation's emails shown open, each on its own. */
const openMessageIds = signal<string[]>([]);
/** Each open email as read once, by its id. */
const readMessages = signal<Record<string, ShownMessage>>({});
/** Bodies with the images from other websites put in, by the email's id. */
const bodiesWithImages = signal<Record<string, string>>({});
const latestConfirmation = signal<ActionResult | null>(null);
const senderAddressesScreen = signal(readSenderAddressesScreen());
const rulesScreen = signal(Core.readRulesScreen() as RulesScreen);
const settingsScreen = signal(Core.readSettingsScreen() as SettingsScreen);
const draftsWrittenByAiApps = signal<string[]>([]);
const paletteIsOpen = signal(false);
const chosenTodoListId = signal<string | null>(null);
const todoScreen = signal(readTodoScreen());
const shownTodoDetail = signal<TodoDetail | null>(null);
const chosenCalendarView = signal<CalendarView>({ kind: "week", day: "" });
const calendarScreen = signal(readCalendarScreen());
const shownEventDetail = signal<EventDetail | null>(null);
const typedNoteSearch = signal("");
const notesScreen = signal(Core.readNotesScreen("") as NotesScreen);
const shownNoteDetail = signal<NoteDetail | null>(null);
const connectionsScreen = signal(Core.readConnectionsScreen() as ConnectionsScreen);
const claudeCodeAndCodexScreen = signal(readClaudeCodeAndCodexScreen());
/** What each notification shown in this run opens when pressed. */
const notificationTargets = new Map<string, string>();

export const hasAccounts = () => accountsExist();
export const licence = () => licenceScreen();
export const page = () => currentPage();
export const sidebar = () => sidebarScreen();
export const today = () => todayScreen();
export const inbox = () => inboxScreen();
export const filters = () => chosenFilters();
export const commandPaletteIsOpen = () => paletteIsOpen();
export const conversation = () => openConversation();
export const confirmation = () => latestConfirmation();
export const senderAddresses = () => senderAddressesScreen();
export const rules = () => rulesScreen();
export const settings = () => settingsScreen();
/** Emails AI apps wrote through the MCP server, to open in the composer. */
export const draftsToShow = () => draftsWrittenByAiApps();
export const todos = () => todoScreen();
export const todoListId = () => chosenTodoListId();
export const shownTodo = () => shownTodoDetail();
export const calendar = () => calendarScreen();
export const calendarView = () => chosenCalendarView();
export const shownEvent = () => shownEventDetail();
export const notes = () => notesScreen();
export const noteSearch = () => typedNoteSearch();
export const shownNote = () => shownNoteDetail();
export const connections = () => connectionsScreen();
export const claudeCodeAndCodex = () => claudeCodeAndCodexScreen();

/** An open email of the conversation, once read. */
export const openMessage = (messageId: string) => readMessages()[messageId] ?? null;
export const messageIsOpen = (messageId: string) => openMessageIds().includes(messageId);

/** The email's HTML, with its remote images once they are loaded. */
export function bodyHtmlOf(message: ShownMessage) {
  return bodiesWithImages()[message.messageId] ?? message.bodyHtml;
}

export const imagesAreLoadedIn = (messageId: string) => messageId in bodiesWithImages();

/** Opens an email of the conversation, or folds it again; the others stay as they are. */
export function toggleMessage(messageId: string) {
  if (messageIsOpen(messageId)) {
    openMessageIds.set(openMessageIds().filter((id) => id !== messageId));
  } else {
    readMessage(messageId);
    openMessageIds.set([...openMessageIds(), messageId]);
  }
}

/** Opens every email of the conversation, or folds all but the newest. */
export function openAllMessages(open: boolean) {
  const shown = openConversation();
  if (!shown) return;
  const ids = open ? shown.messages.map((message) => message.messageId) : [shown.shownMessage.messageId];
  ids.forEach(readMessage);
  openMessageIds.set(ids);
}

function readMessage(messageId: string) {
  if (readMessages()[messageId]) return;
  const message = Core.readMessage(messageId) as ShownMessage | null;
  if (!message) return;
  readMessages.set({ ...readMessages(), [messageId]: message });
  if (message.hasRemoteImages && message.alwaysLoadImagesFromSender) loadImagesIn(messageId);
}

export function goToPage(page: Page) {
  closeConversation();
  if (page === "inbox") chosenFilters.set({ ...chosenFilters(), bundle: null });
  currentPage.set(page);
  readScreensOnDisplay();
}

/** The inbox of every account, or of one when an account is given. */
export function showInboxOf(accountId: string | null) {
  chosenFilters.set({ ...chosenFilters(), accountId });
  goToPage("inbox");
}

/** Changes some filters and keeps the others. */
export function changeFilters(changes: ChosenFilters) {
  chosenFilters.set({ ...chosenFilters(), ...changes });
  inboxScreen.set(readInboxScreen(0, INBOX_ROWS_PER_READ));
}

/** Clears the search and the filter chips; the account and bundle shown stay. */
export function clearFilters() {
  chosenFilters.set({ bundle: chosenFilters().bundle, accountId: chosenFilters().accountId });
  inboxScreen.set(readInboxScreen(0, INBOX_ROWS_PER_READ));
}

/** The accounts, years and people the Inbox can be narrowed to. */
export function filterChoices(typedPerson: string) {
  return Core.readFilterChoices(typedPerson) as FilterChoices;
}

/** The usual Later times, and the time the typed words mean. */
export function laterChoices(typed: string) {
  return Core.readLaterChoices(typed) as LaterChoice[];
}

export function putConversationOff(conversationId: string, choice: LaterChoice) {
  performAndClose({
    type: "putConversationOffUntil",
    conversationId,
    until: choice.until,
    timeLabel: choice.timeLabel,
  });
}

export function openCommandPalette() {
  paletteIsOpen.set(true);
}

export function closeCommandPalette() {
  paletteIsOpen.set(false);
}

export function loadMoreInboxRows() {
  const loaded = inboxScreen();
  if (loaded.rows.length >= loaded.conversationCount) return;
  const more = readInboxScreen(loaded.rows.length, INBOX_ROWS_PER_READ);
  inboxScreen.set({ ...more, firstRowNumber: 0, rows: [...loaded.rows, ...more.rows] });
}

/** Opens the conversation with its newest email and the unread ones open. */
export function showConversation(conversationId: string) {
  const screen = readConversationScreen(conversationId, null);
  readMessages.set({});
  bodiesWithImages.set({});
  openMessageIds.set([]);
  setConversation(screen);
  if (screen) {
    const toOpen = screen.messages
      .filter((message) => message.isUnread || message.messageId === screen.shownMessage.messageId)
      .map((message) => message.messageId);
    toOpen.forEach(readMessage);
    openMessageIds.set(toOpen);
  }
  perform({ type: "openConversation", conversationId });
}

export function closeConversation() {
  openConversation.set(null);
}

/** Where the person was before opening a linked to-do, event, note or email, to go back to. */
type Place = {
  page: Page;
  conversationId: string | null;
  todoId: string | null;
  eventId: string | null;
  noteId: string | null;
  name: string;
};
const placesBefore = signal<{ before: Place; opened: Place }[]>([]);

const PAGE_NAMES: Partial<Record<Page, string>> = {
  today: "Today",
  inbox: "Inbox",
  todo: "To-do",
  calendar: "Calendar",
  notes: "Notes",
  later: "Later",
  newSenders: "New senders",
};

const shortened = (name: string) => (name.length > 40 ? `${name.slice(0, 39)}…` : name);

function currentPlace(): Place {
  const shownConversation = openConversation();
  const todo = currentPage() === "todo" ? shownTodoDetail() : null;
  const event = currentPage() === "calendar" ? shownEventDetail() : null;
  const note = currentPage() === "notes" ? shownNoteDetail() : null;
  return {
    page: currentPage(),
    conversationId: shownConversation?.conversationId ?? null,
    todoId: todo?.todoId ?? null,
    eventId: event?.eventId ?? null,
    noteId: note?.noteId ?? null,
    name: shortened(shownConversation?.subject ?? todo?.title ?? event?.title ?? note?.title ?? PAGE_NAMES[currentPage()] ?? "the last page"),
  };
}

/** Opens something linked to what is shown, remembering where to come back to. */
export function openLinked(open: () => void) {
  const before = currentPlace();
  open();
  placesBefore.set([...placesBefore(), { before, opened: currentPlace() }]);
}

const isSamePlace = (one: Place, other: Place) =>
  one.page === other.page &&
  one.conversationId === other.conversationId &&
  one.todoId === other.todoId &&
  one.eventId === other.eventId &&
  one.noteId === other.noteId;

/** Where the back arrow goes: the place a linked item was opened from, while that item is still what shows. */
export const previousPlace = () => {
  const last = placesBefore().at(-1);
  return last && isSamePlace(last.opened, currentPlace()) ? last.before : null;
};

export function goBackToPreviousPlace() {
  const place = previousPlace();
  if (!place) return;
  placesBefore.set(placesBefore().slice(0, -1));
  goToPage(place.page);
  if (place.todoId) showTodo(place.todoId);
  if (place.eventId) showEvent(place.eventId);
  if (place.noteId) showNote(place.noteId);
  if (place.conversationId) showConversation(place.conversationId);
}


/** Esc: closes the conversation, else leaves the bundle shown. */
export function goBack() {
  if (openConversation()) closeConversation();
  else if (currentPage() === "inbox" && chosenFilters().bundle) showBundle(null);
}

/** Emails whose images are on their way, and those whose images couldn't be fetched. */
const imagesBeingLoaded = signal<string[]>([]);
const imagesThatFailed = signal<string[]>([]);
export const imagesAreLoadingIn = (messageId: string) => imagesBeingLoaded().includes(messageId);
export const imagesFailedIn = (messageId: string) => imagesThatFailed().includes(messageId);

export async function loadImagesIn(messageId: string) {
  if (imagesAreLoadingIn(messageId)) return;
  imagesBeingLoaded.set([...imagesBeingLoaded(), messageId]);
  imagesThatFailed.set(imagesThatFailed().filter((id) => id !== messageId));
  try {
    const html = (await Core.readMessageBodyWithImages(messageId)) as string;
    bodiesWithImages.set({ ...bodiesWithImages(), [messageId]: html });
  } catch {
    imagesThatFailed.set([...imagesThatFailed(), messageId]);
  }
  imagesBeingLoaded.set(imagesBeingLoaded().filter((id) => id !== messageId));
}

/** The one way to change anything. */
export function perform(action: UserAction) {
  const result = Core.performUserAction(action) as ActionResult;
  if (result.confirmation) latestConfirmation.set(result);
  return result;
}

/** All the mail of an archived account, by year. */
export function showArchivedAccount(accountId: string) {
  shownArchivedAccountId.set(accountId);
  goToPage("archivedAccount");
}

/** All the mail of an account, or of every account, by year: what was
 * archived from the inbox too. */
export function showAllMail(accountId: string | null) {
  shownArchivedAccountId.set(accountId);
  goToPage("archivedAccount");
}

export const archivedAccountId = () => shownArchivedAccountId();

/** Stops syncing the account and forgets its password; its mail stays, read-only. */
export function archiveAccount(accountId: string) {
  Core.archiveAccount(accountId);
  showConfirmation("Account archived");
}

/** Deletes the account and all its mail from this computer. */
/** Saves the email's attachment in Downloads and opens it in its app. */
export function openAttachment(messageId: string, index: number) {
  try {
    const path = Core.openAttachment(messageId, index) as string;
    showConfirmation(`Opened ${path.split("/").pop()} from Downloads`);
  } catch (error) {
    showConfirmation(messageOf(error));
  }
}

/** Saves all the email's attachments in one zip file in Downloads. */
export function saveAttachmentsAsZip(messageId: string) {
  try {
    const path = Core.saveAttachmentsAsZip(messageId) as string;
    showConfirmation(`Saved in Downloads: ${path.split("/").pop()}`);
  } catch (error) {
    showConfirmation(messageOf(error));
  }
}

/** Pauses syncing the account, or resumes it. */
/** Asks the servers for new mail now; the sidebar shows them syncing. */
export function checkForNewMail() {
  try {
    Core.checkForNewMail();
    showConfirmation("Checking for new mail…");
  } catch (error) {
    showConfirmation(messageOf(error));
  }
}

export function pauseSyncing(accountId: string, paused: boolean) {
  try {
    Core.pauseSyncing(accountId, paused);
    showConfirmation(paused ? "Syncing paused" : "Syncing again");
  } catch (error) {
    showConfirmation(messageOf(error));
  }
}

export function removeAccount(accountId: string) {
  try {
    Core.removeAccount(accountId);
    showConfirmation("Account removed");
  } catch (error) {
    showConfirmation(messageOf(error));
  }
}

/** Signs in to Gmail or Outlook again in the browser. Resolves with what went wrong, or null. */
export async function signInAgainInBrowser(
  accountId: string,
  openInBrowser: (address: string) => void,
): Promise<string | null> {
  try {
    openInBrowser((await Core.startSigningInAgain(accountId)) as string);
    await Core.finishBrowserSignIn();
    showConfirmation("Signed in again");
    return null;
  } catch (error) {
    return messageOf(error);
  }
}

/** Resolves with what went wrong, or null once the server took the new password. */
export async function signInAgainWithPassword(accountId: string, password: string): Promise<string | null> {
  try {
    await Core.signInAgainWithPassword(accountId, password);
    showConfirmation("Signed in again");
    return null;
  } catch (error) {
    return messageOf(error);
  }
}

export function exportAccountAsMbox(accountId: string) {
  try {
    const mboxFile = Core.exportAccountAsMbox(accountId) as string;
    showConfirmation(`Saved to ${mboxFile}`);
  } catch (error) {
    showConfirmation(messageOf(error));
  }
}

/** Resolves with what is wrong with the licence key or code, or null once Scritto is licensed. */
export async function enterLicence(typed: string): Promise<string | null> {
  try {
    await Core.enterLicence(typed);
    licenceScreen.set(Core.readLicenceScreen() as LicenceScreen);
    return null;
  } catch (error) {
    return messageOf(error);
  }
}

/** Resolves with what went wrong, or null once the trial has started. */
export async function startTrial(): Promise<string | null> {
  try {
    await Core.startTrial();
    licenceScreen.set(Core.readLicenceScreen() as LicenceScreen);
    return null;
  } catch (error) {
    return messageOf(error);
  }
}

export function chooseLook(theme: string, appearance: string) {
  Core.chooseLook(theme, appearance);
  settingsScreen.set(Core.readSettingsScreen() as SettingsScreen);
}

export function chooseAppIcon(appIcon: string) {
  Core.chooseAppIcon(appIcon);
  settingsScreen.set(Core.readSettingsScreen() as SettingsScreen);
  showChosenAppIcon();
}

/** Shows the icon chosen in Settings in the Dock or the app list; test runs leave the system alone. */
export function showChosenAppIcon() {
  if (process.dataDir) Core.showAppIcon(settings().appIcon);
}

/** Shows the app in the theme and appearance chosen in Settings. */
export function showChosenLook() {
  const chosen = settings();
  setTheme((THEMES.find((theme) => theme.id === chosen.theme) ?? THEMES[0]).theme);
  setColorScheme(chosen.appearance === "auto" ? "system" : (chosen.appearance as "light" | "dark"));
}

export function switchSetting(setting: string, isOn: boolean) {
  Core.switchSetting(setting, isOn);
  settingsScreen.set(Core.readSettingsScreen() as SettingsScreen);
}

/** Adds a rule, which also runs on the inbox. Resolves with what went wrong, or null. */
export function addRule(newRule: NewRule): string | null {
  try {
    const changedCount = Core.addRule(newRule) as number;
    const changed = changedCount === 1 ? "1 email" : `${changedCount} emails`;
    const confirmation = changedCount === 0 ? "Rule added" : `Rule added, it changed ${changed}`;
    showConfirmation(confirmation);
    return null;
  } catch (error) {
    return messageOf(error);
  }
}

export function removeRule(ruleId: string) {
  Core.removeRule(ruleId);
}

/** Leaves the conversation's list: one click, an email, or the list's web page. */
export async function unsubscribe(conversationId: string, openInBrowser: (address: string) => void) {
  try {
    const result = (await Core.unsubscribe(conversationId)) as UnsubscribeResult;
    if (result.webPageToOpen) openInBrowser(result.webPageToOpen);
    showConfirmation(result.confirmation);
  } catch (error) {
    showConfirmation(messageOf(error));
  }
}

/** Shows the inbox's mail in one bundle, or with null the inbox without bundles. */
export function showBundle(bundle: string | null) {
  if (currentPage() !== "inbox") goToPage("inbox");
  changeFilters({ bundle });
}

/** For actions on the open conversation that take it off screen (Done, Unread, Trash). */
export function performAndClose(action: UserAction) {
  perform(action);
  closeConversation();
}

/** Starts a new email, reply or forward, and returns its draft's id. */
export function launchArguments() {
  return Core.launchArguments() as string[];
}

export function startDraft(newDraft: NewDraft) {
  return Core.startDraft(newDraft) as string;
}

export function readDraftScreen(draftId: string) {
  return Core.readDraftScreen(draftId) as DraftScreen | null;
}

export function saveDraft(draftId: string, changes: DraftChanges) {
  Core.saveDraft(draftId, changes);
}

/** Who a quick reply to the message would go out from, and the other choices. */
export function readReplySenders(messageId: string) {
  return Core.readReplySenders(messageId) as ReplySenders;
}

/** The styled version of the draft, sent along with its plain text. */
export function saveDraftHtml(draftId: string, html: string) {
  Core.saveDraftHtml(draftId, html);
}

/** Lets the person pick files and adds them to the draft. */
export async function attachFiles(draftId: string) {
  const files = [];
  for (const picked of await Picker.pickFiles({ multiple: true })) {
    if (!picked.file) continue;
    files.push({ name: picked.name, type: picked.type, data: new Uint8Array(await picked.file.arrayBuffer()) });
  }
  addFilesToDraft(draftId, files);
}

/** Adds files (picked, dropped or pasted) to the draft as attachments. */
export function addFilesToDraft(draftId: string, files: { name: string; type: string; data: Uint8Array }[]) {
  for (const file of files) {
    Core.addAttachmentToDraft(draftId, file.name, file.type || "application/octet-stream", file.data);
  }
}

/** A reply moved from its window back under its conversation: the draft and
 * the text written so far, as the editor's JSON. */
export type DockedReply = { draftId: string; doc: unknown };
const dockedReplies = signal<Record<string, DockedReply>>({});

/** Puts the reply back in its conversation's quick reply, and shows the conversation. */
export function dockReply(conversationId: string, reply: DockedReply) {
  dockedReplies.set({ ...dockedReplies(), [conversationId]: reply });
  showConversation(conversationId);
}

/** The reply moved back to this conversation, if one waits for it (reactive). */
export function dockedReplyFor(conversationId: string) {
  return dockedReplies()[conversationId] ?? null;
}

/** The reply moved back to this conversation, once. */
export function takeDockedReply(conversationId: string) {
  const reply = dockedReplies()[conversationId];
  if (!reply) return null;
  const { [conversationId]: _, ...others } = dockedReplies();
  dockedReplies.set(others);
  return reply;
}

export function removeAttachment(attachmentId: string) {
  Core.removeAttachmentFromDraft(attachmentId);
}

export function discardDraft(draftId: string) {
  Core.discardDraft(draftId);
}

export function addSenderAddress(accountId: string, emailAddress: string): string | null {
  try {
    Core.addSenderAddress(accountId, emailAddress);
    return null;
  } catch (error) {
    return messageOf(error);
  }
}

export function saveSenderAddress(senderAddress: SenderAddress) {
  Core.saveSenderAddress(senderAddress);
}

export function removeSenderAddress(senderAddressId: string) {
  Core.removeSenderAddress(senderAddressId);
}

export function chooseTodoList(listId: string | null) {
  chosenTodoListId.set(listId);
  todoScreen.set(readTodoScreen());
}

/** Shows the to-do in the detail panel of the To-do page. */
export function showTodo(todoId: string) {
  if (currentPage() !== "todo") goToPage("todo");
  shownTodoDetail.set(readTodoDetail(todoId));
}

export function closeTodo() {
  shownTodoDetail.set(null);
}

/** The day and list the typed words name, shown while typing. */
export function typedTodo(typed: string) {
  return Core.readTypedTodo(typed) as TypedTodo;
}

export function addTodo(newTodo: NewTodo) {
  return Core.addTodo(newTodo) as string;
}

export function saveTodo(todoId: string, changes: TodoChanges) {
  Core.saveTodo(todoId, changes);
  if (changes.remindAt !== null) askToShowNotifications();
}

export function linkIssueToEmail(todoId: string, messageId: string) {
  Core.linkIssueToEmail(todoId, messageId);
}

export function unlinkIssueFromEmail(todoId: string) {
  Core.unlinkIssueFromEmail(todoId);
}

export function addTodoStep(todoId: string, title: string) {
  Core.addTodoStep(todoId, title);
}

export function setTodoStepDone(stepId: string, isDone: boolean) {
  Core.setTodoStepDone(stepId, isDone);
}

export function removeTodoStep(stepId: string) {
  Core.removeTodoStep(stepId);
}

export function addTodoList(name: string, colour: string | null) {
  return Core.addTodoList(name, colour) as string;
}

export function removeTodoList(listId: string) {
  if (chosenTodoListId() === listId) chosenTodoListId.set(null);
  Core.removeTodoList(listId);
}

/** Puts an hour for the to-do in the calendar. */
export function blockTime(todoId: string) {
  return Core.blockTimeForTodo(todoId) as string;
}

/** A reminder: a to-do with a time. */
export function addTodoWithTime(title: string, remindAt: number, fromMessageId: string | null) {
  const todoId = Core.addTodoWithTime(title, remindAt, fromMessageId) as string;
  askToShowNotifications();
  return todoId;
}

/** Puts an event invited to by email in the calendar. */
export function addInvitationToCalendar(invitationId: string) {
  Core.addInvitationToCalendar(invitationId);
}

export function ignoreInvitation(invitationId: string) {
  Core.ignoreInvitation(invitationId);
}

/** Starts (or opens again) the notes for a call, and shows them. */
export function startMeetingNote(eventId: string) {
  showNote(Core.startMeetingNote(eventId) as string);
}

export function switchCalendarSetting(setting: string, isOn: boolean) {
  Core.switchSetting(setting, isOn);
  calendarScreen.set(readCalendarScreen());
}

export function changeCalendarView(view: CalendarView) {
  chosenCalendarView.set(view);
  calendarScreen.set(readCalendarScreen());
}

/** Shows the event in the panel of the Calendar page, on its week. */
export function showEvent(eventId: string) {
  const detail = readEventDetail(eventId);
  if (!detail) return;
  if (currentPage() !== "calendar") goToPage("calendar");
  changeCalendarView({ ...chosenCalendarView(), day: detail.day });
  shownEventDetail.set(detail);
}

export function closeEvent() {
  shownEventDetail.set(null);
}

/** Adds an event and shows it. */
export function addEvent(newEvent: NewEvent) {
  showEvent(Core.addEvent(newEvent) as string);
}

export function saveEvent(eventId: string, changes: EventChanges) {
  Core.saveEvent(eventId, changes);
  if (changes.alertMinutesBefore !== null) askToShowNotifications();
}

export function addCalendarOnThisComputer(name: string, colour: string | null) {
  Core.addCalendarOnThisComputer(name, colour);
}

export function showCalendar(calendarId: string, isShown: boolean) {
  Core.showCalendar(calendarId, isShown);
}

export function removeCalendarOnThisComputer(calendarId: string) {
  Core.removeCalendarOnThisComputer(calendarId);
}

/** Resolves with what went wrong, or null once the calendars are added. */
export async function addCalendarAccount(newAccount: NewCalendarAccount): Promise<string | null> {
  try {
    await Core.addCalendarAccount(newAccount);
    return null;
  } catch (error) {
    return messageOf(error);
  }
}

export function removeCalendarAccount(calendarAccountId: string) {
  Core.removeCalendarAccount(calendarAccountId);
}

/** What pressing a notification opens. */
export function openNotification(notificationId: string) {
  const [kind, id] = (notificationTargets.get(notificationId) ?? notificationId).split(":");
  if (kind === "conversation") {
    goToPage("today");
    showConversation(id);
  }
  if (kind === "todo") showTodo(id);
  if (kind === "event") showEvent(id);
}

/** The conversation Claude Code or Codex is drafting a reply for, and which of them does. */
export const replyBeingDrafted = signal<{ conversationId: string; appName: string } | null>(null);

/** Draft reply: the AI app used last writes the draft in the background; it shows in the reply box. */
export function draftReplyWithAiApp(conversationId: string) {
  const appName = Core.draftReplyWithAiApp(conversationId) as string | null;
  if (appName) replyBeingDrafted.set({ conversationId, appName });
  else showConfirmation("To draft replies, connect Claude Code or Codex in Settings › Connections");
}

/** A message in the toast, with nothing to undo. */
function showConfirmation(confirmation: string) {
  latestConfirmation.set({ confirmation, canBeUndone: false, draftToReopen: null, replyToMessageId: null });
}

export function dismissConfirmation() {
  latestConfirmation.set(null);
}

export function tryWithDemoMail() {
  Core.addDemoMailbox();
  accountsAdded();
}

/** Resolves with what went wrong, or null once the account is added. */
export async function addPasswordAccount(newAccount: NewPasswordAccount): Promise<string | null> {
  try {
    await Core.addPasswordAccount(newAccount);
    accountsAdded();
    return null;
  } catch (error) {
    return messageOf(error);
  }
}

/** Resolves with what went wrong, or null once the mail is in. */
export async function importFromThunderbird(): Promise<string | null> {
  try {
    const addedCount = (await Core.importFromThunderbird()) as number;
    const added = addedCount === 1 ? "1 email" : `${addedCount} emails`;
    showConfirmation(`Brought in ${added} from Thunderbird`);
    accountsAdded();
    return null;
  } catch (error) {
    return messageOf(error);
  }
}

/** Opens the provider's sign-in page in the browser, then waits for the person to sign in there. */
export async function signInInBrowser(
  provider: "gmail" | "outlook" | "google-calendar",
  openInBrowser: (address: string) => void,
): Promise<string | null> {
  try {
    openInBrowser((await Core.startBrowserSignIn(provider)) as string);
    await Core.finishBrowserSignIn();
    if (provider !== "google-calendar") accountsAdded();
    return null;
  } catch (error) {
    return messageOf(error);
  }
}

/** Runs for as long as the app does. */
export async function keepScreensUpToDate() {
  Notifications.on("press", ({ id }) => openNotification(id));
  // So the trial's days count down, and it ends, while Scritto stays open.
  setInterval(() => licenceScreen.set(Core.readLicenceScreen() as LicenceScreen), 60 * 60 * 1000);
  let seenChangeNumber = Core.latestChangeNumber();
  for (;;) {
    seenChangeNumber = await Core.waitUntilSomethingChanges(seenChangeNumber);
    readScreensOnDisplay();
  }
}

function accountsAdded() {
  accountsExist.set(true);
  goToPage("today");
}

function setConversation(screen: ConversationScreen | null) {
  openConversation.set(screen);
}

export function searchNotes(search: string) {
  typedNoteSearch.set(search);
  notesScreen.set(Core.readNotesScreen(search) as NotesScreen);
}

/** Shows the note in the editor of the Notes page. */
export function showNote(noteId: string) {
  goToPage("notes");
  shownNoteDetail.set(Core.readNoteDetail(noteId) as NoteDetail | null);
}

/** Starts a note, about an email and quoting a passage of it when given them, and shows it. */
export function startNote(fromMessageId: string | null, passage: string) {
  showNote(Core.startNote(fromMessageId, passage) as string);
}

export function startTitledNote(title: string) {
  return Core.startTitledNote(title) as string;
}

/** What the words typed in ⌘K would add, and the mail, to-dos and notes they find. */
export function readQuickCapture(typed: string) {
  return Core.readQuickCapture(typed) as QuickCapture;
}

/** The next few emails the words typed in ⌘K find, after those already shown. */
export function readMoreFoundMail(typed: string, alreadyShown: number) {
  return Core.readMoreFoundMail(typed, alreadyShown) as InboxRow[];
}

export function saveNote(noteId: string, document: string) {
  Core.saveNote(noteId, document);
}

/** Resolves with what went wrong, or null once the connection imported its items. */
export async function addConnection(newConnection: NewConnection): Promise<string | null> {
  try {
    await Core.addConnection(newConnection);
    return null;
  } catch (error) {
    return messageOf(error);
  }
}

export async function syncConnection(connectionId: string) {
  // What went wrong is kept on the connection, where the page shows it.
  await Core.syncConnection(connectionId).catch(() => {});
}

export function removeConnection(connectionId: string) {
  Core.removeConnection(connectionId);
}

/** Adds Scritto to the Claude app's MCP servers; says what went wrong, if anything. */
export async function addToClaudeApp(): Promise<string | null> {
  try {
    Core.addToClaudeApp();
    return null;
  } catch (error) {
    return messageOf(error);
  }
}

/** Adds Scritto to Codex's MCP servers (its app, CLI and IDE extension); says what went wrong, if anything. */
export async function addToCodex(): Promise<string | null> {
  try {
    Core.addToCodex();
    return null;
  } catch (error) {
    return messageOf(error);
  }
}

export function setAiPermission(accountId: string, permission: AiPermission, isAllowed: boolean) {
  Core.setAiPermission(accountId, permission, isAllowed);
}

export function setSameAiPermissionsForEveryAccount(isOn: boolean) {
  Core.setSameAiPermissionsForEveryAccount(isOn);
}

export function undoAiActivity(activityId: string) {
  Core.undoAiActivity(activityId);
}

export function disconnectAiApps() {
  Core.disconnectAiApps();
}

/** Opens what Claude Code or Codex made: the reply in its conversation, the to-do or the note. */
export function reviewAiActivity(row: ActivityRow) {
  if (row.conversationId && row.madeKind === "draft") showConversation(row.conversationId);
  if (row.madeKind === "todo") showTodo(row.madeId);
  if (row.madeKind === "note") showNote(row.madeId);
}

/** Asks once for the permission, when the person first sets a reminder or alert. */
async function askToShowNotifications() {
  if ((await Notifications.permission()) === "default") await Notifications.requestPermission();
}

function showDueNotifications() {
  for (const due of Core.takeDueNotifications() as DueNotification[]) {
    notificationTargets.set(due.notificationId, due.opens);
    Notifications.show({ id: due.notificationId, title: due.title, body: due.body });
  }
}

function readScreensOnDisplay() {
  showDueNotifications();
  const draftIds = Core.takeDraftsToShow() as string[];
  if (draftIds.length > 0) draftsWrittenByAiApps.set(draftIds);
  sidebarScreen.set(readSidebarScreen());
  if (currentPage() === "today" || currentPage() === "newSenders") todayScreen.set(readTodayScreen());
  if (currentPage() === "inbox" || currentPage() === "later" || currentPage() === "archivedAccount") {
    const rowsOnScreen = Math.max(inboxScreen().rows.length, INBOX_ROWS_PER_READ);
    inboxScreen.set(readInboxScreen(0, rowsOnScreen));
  }
  if (currentPage() === "senderAddresses") senderAddressesScreen.set(readSenderAddressesScreen());
  if (currentPage() === "rules") rulesScreen.set(Core.readRulesScreen() as RulesScreen);
  if (currentPage() === "settings" || currentPage() === "blockedSenders") {
    settingsScreen.set(Core.readSettingsScreen() as SettingsScreen);
  }
  if (currentPage() === "todo") {
    todoScreen.set(readTodoScreen());
    const todo = shownTodoDetail();
    if (todo) shownTodoDetail.set(readTodoDetail(todo.todoId));
  }
  if (currentPage() === "notes") {
    notesScreen.set(Core.readNotesScreen(typedNoteSearch()) as NotesScreen);
    const note = shownNoteDetail();
    if (note) shownNoteDetail.set(Core.readNoteDetail(note.noteId) as NoteDetail | null);
  }
  if (currentPage() === "connections" || currentPage() === "settings") {
    connectionsScreen.set(Core.readConnectionsScreen() as ConnectionsScreen);
  }
  if (["connections", "claudeCodeAndCodex", "settings"].includes(currentPage())) {
    claudeCodeAndCodexScreen.set(readClaudeCodeAndCodexScreen());
  }
  if (currentPage() === "calendar") {
    calendarScreen.set(readCalendarScreen());
    const event = shownEventDetail();
    if (event) shownEventDetail.set(readEventDetail(event.eventId));
  }
  const shown = openConversation();
  if (shown) {
    const screen = readConversationScreen(shown.conversationId, null);
    setConversation(screen);
    // A new email in the open conversation shows open.
    const newest = screen?.shownMessage.messageId;
    if (newest && newest !== shown.shownMessage.messageId && !messageIsOpen(newest)) toggleMessage(newest);
  }
}

function messageOf(error: unknown) {
  return error instanceof Error ? error.message : String(error);
}

function readClaudeCodeAndCodexScreen() {
  return Core.readClaudeCodeAndCodexScreen() as ClaudeCodeAndCodexScreen;
}

function readSidebarScreen() {
  return Core.readSidebarScreen() as SidebarScreen;
}

function readTodayScreen() {
  return Core.readTodayScreen() as TodayScreen;
}

function readInboxScreen(firstRowNumber: number, rowCount: number) {
  const filtersOfPage =
    currentPage() === "later"
      ? { view: "later" }
      : currentPage() === "archivedAccount"
        ? { view: "archivedAccount", accountId: shownArchivedAccountId() }
        : { ...chosenFilters(), view: "inbox" };
  return Core.readInboxScreen(filtersOfPage, firstRowNumber, rowCount) as InboxScreen;
}

function readSenderAddressesScreen() {
  return Core.readSenderAddressesScreen() as SenderAddressesScreen;
}

function readTodoScreen() {
  return Core.readTodoScreen(chosenTodoListId()) as TodoScreen;
}

function readTodoDetail(todoId: string) {
  return Core.readTodoDetail(todoId) as TodoDetail | null;
}

function readCalendarScreen() {
  return Core.readCalendarScreen(chosenCalendarView()) as CalendarScreen;
}

function readEventDetail(eventId: string) {
  return Core.readEventDetail(eventId) as EventDetail | null;
}

function readConversationScreen(conversationId: string, shownMessageId: string | null) {
  return Core.readConversationScreen(conversationId, shownMessageId) as ConversationScreen | null;
}
