// The whole TSX side of the bridge, as AppModel is for SwiftUI: Rust owns
// state and rules; this holds the screens it last read, sends actions, and
// re-reads the screens the core says changed.
import { signal } from "nsh";
import { Scritto } from "scritto-native";

export type RowKind = "reply" | "todo" | "reminder" | "newToRead" | "newSender" | "event";
export interface TodayRow { id: string; kind: RowKind; title: string; detail: string; timeLabel: string; messageId: string | null }
export interface TodaySection { title: string; rows: TodayRow[] }
export interface BundleCard { name: string; count: number; senders: string[] }
export interface TodayView { greeting: string; needsYou: TodaySection[]; comingUp: TodayRow[]; bundles: BundleCard[] }
export interface MessageSummary {
  id: string; account: string; fromName: string; fromAddress: string; subject: string; preview: string;
  timeLabel: string; unread: boolean; hasAttachment: boolean; linkedTodo: string | null;
}
export interface InboxView { unread: number; messages: MessageSummary[] }
export interface MessageDetail { summary: MessageSummary; to: string[]; dateLabel: string; htmlBody: string }

export type Page = "today" | "inbox";
export type Action =
  | { type: "openMessage"; id: string }
  | { type: "markReplied"; id: string }
  | { type: "decideSender"; id: string; decision: "allow" | "blockSender" | "blockDomain" };

export const version = Scritto.version();
export const page = signal<Page>("today");
export const query = signal("");
export const today = signal<TodayView>(Scritto.today() as TodayView);
export const inbox = signal<InboxView>(Scritto.inbox("") as InboxView);
/** The email shown on top of the current page (null: the list shows). */
export const opened = signal<MessageDetail | null>(null);

/** The only write path. */
export function send(action: Action) {
  reload(Scritto.dispatch(action));
}

export function open(id: string) {
  opened.set(Scritto.message(id) as MessageDetail | null);
  send({ type: "openMessage", id });
}

export function close() {
  opened.set(null);
}

export function setQuery(q: string) {
  query.set(q);
  reload(["inbox"]);
}

export function go(p: Page) {
  close();
  page.set(p);
}

function reload(topics: string[]) {
  for (const t of topics) {
    if (t === "today") today.set(Scritto.today() as TodayView);
    else if (t === "inbox") inbox.set(Scritto.inbox(query()) as InboxView);
    else if (t === "message") {
      const id = opened()?.summary.id;
      if (id) opened.set(Scritto.message(id) as MessageDetail | null);
    }
  }
}
