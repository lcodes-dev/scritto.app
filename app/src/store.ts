// What the app shows right now. The Rust core owns all mail state: this file
// keeps the screens it last read, sends user actions to it, and reads the
// screens on display again whenever the core says something changed.
import { signal } from "nsh";
import path from "path";
import process from "process";
import { Core } from "scritto-native";
import type { ActionResult } from "./core-types/ActionResult";
import type { InboxScreen } from "./core-types/InboxScreen";
import type { MessageScreen } from "./core-types/MessageScreen";
import type { SidebarScreen } from "./core-types/SidebarScreen";
import type { TodayScreen } from "./core-types/TodayScreen";
import type { UserAction } from "./core-types/UserAction";

export type Page = "today" | "inbox";

const INBOX_ROWS_PER_READ = 100;

Core.openProfile(process.dataDir ? path.join(process.dataDir, "profile") : null);

const currentPage = signal<Page>("today");
const inboxSearchText = signal("");
const sidebarScreen = signal(readSidebarScreen());
const todayScreen = signal(readTodayScreen());
const inboxScreen = signal(readInboxScreen(0, INBOX_ROWS_PER_READ));
const openMessage = signal<MessageScreen | null>(null);
const latestConfirmation = signal<ActionResult | null>(null);

export const page = () => currentPage();
export const sidebar = () => sidebarScreen();
export const today = () => todayScreen();
export const inbox = () => inboxScreen();
export const searchText = () => inboxSearchText();
export const message = () => openMessage();
export const confirmation = () => latestConfirmation();

export function goToPage(page: Page) {
  closeMessage();
  currentPage.set(page);
  readScreensOnDisplay();
}

export function searchInbox(text: string) {
  inboxSearchText.set(text);
  inboxScreen.set(readInboxScreen(0, INBOX_ROWS_PER_READ));
}

export function loadMoreInboxRows() {
  const loaded = inboxScreen();
  if (loaded.rows.length >= loaded.totalMessageCount) return;
  const more = readInboxScreen(loaded.rows.length, INBOX_ROWS_PER_READ);
  inboxScreen.set({ ...more, firstRowNumber: 0, rows: [...loaded.rows, ...more.rows] });
}

export function showMessage(messageId: string) {
  openMessage.set(Core.readMessageScreen(messageId) as MessageScreen | null);
  perform({ type: "openMessage", messageId });
}

export function closeMessage() {
  openMessage.set(null);
}

/** The one way to change anything. */
export function perform(action: UserAction) {
  const result = Core.performUserAction(action) as ActionResult;
  if (result.confirmation) latestConfirmation.set(result);
}

/** For actions on the open email that take it off screen (Done, Unread, Trash). */
export function performAndClose(action: UserAction) {
  perform(action);
  closeMessage();
}

export function dismissConfirmation() {
  latestConfirmation.set(null);
}

/** Runs for as long as the app does. */
export async function keepScreensUpToDate() {
  let seenChangeNumber = Core.latestChangeNumber();
  for (;;) {
    seenChangeNumber = await Core.waitUntilSomethingChanges(seenChangeNumber);
    readScreensOnDisplay();
  }
}

function readScreensOnDisplay() {
  sidebarScreen.set(readSidebarScreen());
  if (currentPage() === "today") todayScreen.set(readTodayScreen());
  if (currentPage() === "inbox") {
    const rowsOnScreen = Math.max(inboxScreen().rows.length, INBOX_ROWS_PER_READ);
    inboxScreen.set(readInboxScreen(0, rowsOnScreen));
  }
  const shown = openMessage();
  if (shown) openMessage.set(Core.readMessageScreen(shown.messageId) as MessageScreen | null);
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
