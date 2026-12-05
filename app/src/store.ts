// What the app shows right now. The Rust core owns all mail state: this file
// keeps the screens it last read, sends user actions to it, and reads the
// screens on display again whenever the core says something changed.
import { signal } from "nsh";
import path from "path";
import process from "process";
import { Core } from "scritto-native";
import type { ActionResult } from "./core-types/ActionResult";
import type { ConversationScreen } from "./core-types/ConversationScreen";
import type { InboxScreen } from "./core-types/InboxScreen";
import type { NewPasswordAccount } from "./core-types/NewPasswordAccount";
import type { SidebarScreen } from "./core-types/SidebarScreen";
import type { TodayScreen } from "./core-types/TodayScreen";
import type { UserAction } from "./core-types/UserAction";

export type Page = "today" | "inbox" | "addAccount";

const INBOX_ROWS_PER_READ = 100;

Core.openProfile(process.dataDir ? path.join(process.dataDir, "profile") : null);

const accountsExist = signal(Core.hasAccounts() as boolean);
const currentPage = signal<Page>("today");
const inboxSearchText = signal("");
const sidebarScreen = signal(readSidebarScreen());
const todayScreen = signal(readTodayScreen());
const inboxScreen = signal(readInboxScreen(0, INBOX_ROWS_PER_READ));
const openConversation = signal<ConversationScreen | null>(null);
const bodyWithImages = signal<{ messageId: string; html: string } | null>(null);
const latestConfirmation = signal<ActionResult | null>(null);

export const hasAccounts = () => accountsExist();
export const page = () => currentPage();
export const sidebar = () => sidebarScreen();
export const today = () => todayScreen();
export const inbox = () => inboxScreen();
export const searchText = () => inboxSearchText();
export const conversation = () => openConversation();
export const confirmation = () => latestConfirmation();

/** The shown email's HTML, with its remote images once they are loaded. */
export function shownBodyHtml() {
  const shown = openConversation()?.shownMessage;
  const loaded = bodyWithImages();
  if (!shown) return "";
  return loaded?.messageId === shown.messageId ? loaded.html : shown.bodyHtml;
}

export const imagesAreLoaded = () => bodyWithImages()?.messageId === openConversation()?.shownMessage.messageId;

export function goToPage(page: Page) {
  closeConversation();
  currentPage.set(page);
  readScreensOnDisplay();
}

export function searchInbox(text: string) {
  inboxSearchText.set(text);
  inboxScreen.set(readInboxScreen(0, INBOX_ROWS_PER_READ));
}

export function loadMoreInboxRows() {
  const loaded = inboxScreen();
  if (loaded.rows.length >= loaded.conversationCount) return;
  const more = readInboxScreen(loaded.rows.length, INBOX_ROWS_PER_READ);
  inboxScreen.set({ ...more, firstRowNumber: 0, rows: [...loaded.rows, ...more.rows] });
}

export function showConversation(conversationId: string) {
  setConversation(readConversationScreen(conversationId, null));
  perform({ type: "openConversation", conversationId });
}

export function showMessageInConversation(messageId: string) {
  const shown = openConversation();
  if (shown) setConversation(readConversationScreen(shown.conversationId, messageId));
}

export function closeConversation() {
  openConversation.set(null);
}

export async function loadImages() {
  const shown = openConversation()?.shownMessage;
  if (!shown) return;
  const html = (await Core.readMessageBodyWithImages(shown.messageId)) as string;
  bodyWithImages.set({ messageId: shown.messageId, html });
}

/** The one way to change anything. */
export function perform(action: UserAction) {
  const result = Core.performUserAction(action) as ActionResult;
  if (result.confirmation) latestConfirmation.set(result);
}

/** For actions on the open conversation that take it off screen (Done, Unread, Trash). */
export function performAndClose(action: UserAction) {
  perform(action);
  closeConversation();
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

/** Opens Google's sign-in page in the browser, then waits for the person to sign in there. */
export async function signInWithGoogle(openInBrowser: (address: string) => void): Promise<string | null> {
  try {
    openInBrowser((await Core.startGoogleSignIn()) as string);
    await Core.finishGoogleSignIn();
    accountsAdded();
    return null;
  } catch (error) {
    return messageOf(error);
  }
}

/** Runs for as long as the app does. */
export async function keepScreensUpToDate() {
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
  const shown = screen?.shownMessage;
  if (shown?.hasRemoteImages && shown.alwaysLoadImagesFromSender && !imagesAreLoaded()) loadImages();
}

function readScreensOnDisplay() {
  sidebarScreen.set(readSidebarScreen());
  if (currentPage() === "today") todayScreen.set(readTodayScreen());
  if (currentPage() === "inbox") {
    const rowsOnScreen = Math.max(inboxScreen().rows.length, INBOX_ROWS_PER_READ);
    inboxScreen.set(readInboxScreen(0, rowsOnScreen));
  }
  const shown = openConversation();
  if (shown) setConversation(readConversationScreen(shown.conversationId, shown.shownMessage.messageId));
}

function messageOf(error: unknown) {
  return error instanceof Error ? error.message : String(error);
}

function readSidebarScreen() {
  return Core.readSidebarScreen() as SidebarScreen;
}

function readTodayScreen() {
  return Core.readTodayScreen() as TodayScreen;
}

function readInboxScreen(firstRowNumber: number, rowCount: number) {
  return Core.readInboxScreen({ searchText: inboxSearchText() }, firstRowNumber, rowCount) as InboxScreen;
}

function readConversationScreen(conversationId: string, shownMessageId: string | null) {
  return Core.readConversationScreen(conversationId, shownMessageId) as ConversationScreen | null;
}
