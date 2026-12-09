// One conversation, drawn over the list it was opened from. Back (or Esc)
// returns. One scroll holds it all: the subject, each email in its own box
// (oldest first, opening and folding on its own, with its own Reply and
// Forward), then the reply box. The Linked panel sits beside it.
import { effect, openUrl, Scroll, signal, Text, untracked, View, WebView, type WebViewRef } from "nsh";
import { Button as BaseButton, Menu, TitleBar } from "nsh/base";
import type { ConversationMessage } from "../core-types/ConversationMessage";
import type { ConversationScreen } from "../core-types/ConversationScreen";
import type { DraftAttachment } from "../core-types/DraftAttachment";
import type { MeetingInEmail } from "../core-types/MeetingInEmail";
import type { OutgoingReply } from "../core-types/OutgoingReply";
import type { SenderChoice } from "../core-types/SenderChoice";
import type { ShownMessage } from "../core-types/ShownMessage";
import {
  addInvitationToCalendar,
  bodyHtmlOf,
  ignoreInvitation,
  closeConversation,
  goBackToPreviousPlace,
  previousPlace,
  discardDraft,
  draftReplyWithAiApp,
  replyBeingDrafted,
  filters,
  imagesAreLoadedIn,
  imagesAreLoadingIn,
  imagesFailedIn,
  loadImagesIn,
  messageIsOpen,
  openAllMessages,
  openMessage,
  page,
  perform,
  performAndClose,
  readDraftScreen,
  readReplySenders,
  addFilesToDraft,
  dockedReplyFor,
  takeDockedReply,
  removeAttachment,
  saveAttachmentsAsZip,
  saveDraft,
  saveDraftHtml,
  attachFiles,
  sidebar,
  startDraft,
  type Page,
  startNote,
  toggleMessage,
} from "../store";
import { BundleBar } from "../BundleBar";
import { FOLLOW_UP_CHOICES, openComposer, writeEmail } from "../Composer";
import { LaterPopover } from "../LaterPopover";
import { LinkedLine } from "../LinkedLine";
import { AddFromEmailPopover } from "../PlanPopovers";
import { AttachmentCard, AttachmentPills } from "../ui/Attachment";
import { Avatar } from "../ui/Avatar";
import { Button, PopupTrigger, ToolbarDivider } from "../ui/Button";
import {
  createEmailEditor,
  DraftAttachmentChips,
  EditorButton,
  type EmailFile,
  EmailTextEditor,
  FormattingButtons,
  AttachDropZone,
  createDragState,
  belowAsHtml,
  droppedFiles,
  QuotedBelow,
} from "../ui/EmailEditor";
import { Icon } from "../ui/Icon";
import { COLUMN_WIDTH, headingFont, pageHeaderPadding } from "../ui/Layout";
import { MENU_POPUP_CLASS, TextMenuItem } from "../ui/TextMenuItem";

/** The size of every email's text, open or folded. */
const TEXT_SIZE = 13.5;

// No scripts of its own, no network: images and styles only from the email
// itself (remote images are put in by the core once the person allows them).
// The page is as tall as the email, so the conversation scrolls as one.
function pageForEmailBody(bodyHtml: string) {
  return `<!doctype html><html><head><meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline'">
<style>
  :root { color-scheme: light dark; }
  html, body { margin: 0; padding: 0; background: transparent; overflow: hidden; }
  #scritto-email { display: flow-root; padding: 2px 0 6px; font: ${TEXT_SIZE}px/1.6 -apple-system, system-ui, sans-serif; overflow-wrap: anywhere; }
  /* Every email in one font and size, as Spark and Outlook show them; its
     colours, bold, links and headings stay as the sender made them. */
  #scritto-email :is(p, div, span, font, td, th, li, dd, dt, blockquote, a, b, i, u, em, strong, small, center, pre, code) {
    font-family: inherit !important; font-size: inherit !important; line-height: inherit !important;
  }
  #scritto-email :is(h1, h2, h3, h4, h5, h6) { font-family: inherit !important; line-height: 1.3 !important; }
  #scritto-email h1 { font-size: 1.45em !important; }
  #scritto-email h2 { font-size: 1.3em !important; }
  #scritto-email :is(h3, h4, h5, h6) { font-size: 1.1em !important; }
  #scritto-email :is(pre, code) { font-family: ui-monospace, Menlo, monospace !important; }
  #scritto-email blockquote { margin: 6px 0 6px 2px; padding-left: 12px; border-left: 2px solid rgba(128,128,128,.35); color: #777; }
  #scritto-email p { margin: 0 0 0.7em; }
  img { max-width: 100%; height: auto; }
  table { max-width: 100%; }
  a { color: #2f6bff; }
</style></head><body><div id="scritto-email">${bodyHtml}</div></body></html>`;
}

const BACK_LABELS: Record<Page, string> = {
  today: "Today",
  newSenders: "New senders",
  inbox: "Inbox",
  later: "Later",
  todo: "To-do",
  calendar: "Calendar",
  notes: "Notes",
  connections: "Back",
  claudeCodeAndCodex: "Back",
  addAccount: "Back",
  senderAddresses: "Back",
  rules: "Rules",
  blockedSenders: "Back",
  settings: "Back",
  licence: "Back",
  archivedAccount: "Back",
};

/** A little wider than the lists, for reading. */
const READING_WIDTH = COLUMN_WIDTH + 160;

/** The words the Inbox was filtered by, which are marked in the emails that have them. */
const searchWords = () =>
  (filters().searchText ?? "")
    .split(/\s+/)
    .filter((word) => word.length > 1)
    .map((word) => word.toLowerCase());

function hasSearchWords(message: ConversationMessage) {
  const text = `${message.preview} ${openMessage(message.messageId)?.bodyHtml ?? ""}`.toLowerCase();
  return searchWords().every((word) => text.includes(word));
}

/** Marks the searched words in the email's text, leaving its tags alone. */
function withSearchWordsMarked(bodyHtml: string) {
  if (searchWords().length === 0) return bodyHtml;
  const escaped = searchWords().map((word) => word.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"));
  const wordPattern = new RegExp(`(${escaped.join("|")})`, "gi");
  return bodyHtml.replace(/>([^<]+)/g, (_, text: string) => `>${text.replace(wordPattern, '<mark style="background:#f6dfa0;color:inherit;border-radius:3px">$1</mark>')}`);
}

/** Whether the email matches the filters the list was narrowed by; the others show greyed. */
function matchesFilters(message: ConversationMessage) {
  const chosen = filters();
  if (searchWords().length > 0 && !hasSearchWords(message)) return false;
  if (chosen.onlyWithAttachments && message.attachmentNames.length === 0) return false;
  if (chosen.onlyUnread && !message.isUnread) return false;
  const people = chosen.people ?? [];
  if (people.length > 0 && !people.some((person) => message.addresses.includes(person.toLowerCase()))) return false;
  return true;
}

export function ConversationPage(props: { conversation: ConversationScreen }) {
  const conversationId = () => props.conversation.conversationId;
  const shown = () => props.conversation.shownMessage;
  const hasLinked = () => props.conversation.linked.length > 0;
  const allOpen = () => props.conversation.messages.every((message) => messageIsOpen(message.messageId));
  const bodyViews: Record<string, WebViewRef> = {};
  const noteAboutEmail = async () => {
    startNote(shown().messageId, await selectedTextIn(bodyViews[shown().messageId]));
  };
  const showsSeveralAccounts = () => sidebar().accounts.length > 1;
  return (
    <View class="absolute inset-0 bg-background">
      <TitleBar class="h-[56px] items-center gap-0.5 border-b border-border" style={pageHeaderPadding(16)}>
        <If
          when={previousPlace()}
          else={
            <Button label={BACK_LABELS[page()]} icon="back" look="quiet" hint="Back to the list (Esc)" onPress={closeConversation} />
          }
        >
          {(place) => <Button label={`Back to ${place().name}`} icon="back" look="quiet" onPress={goBackToPreviousPlace} />}
        </If>
        <ToolbarDivider />
        <If when={props.conversation.isInInbox}>
          <Button
            label="Done"
            icon="done"
            look="quiet"
            hint="Archive (E)"
            onPress={() => performAndClose({ type: "archiveConversation", conversationId: conversationId() })}
          />
        </If>
        <If when={props.conversation.isInInbox && page() !== "later"}>
          <LaterPopover conversationId={conversationId()} />
        </If>
        <If when={page() === "later"}>
          <Button
            label="Bring back"
            icon="inbox"
            look="quiet"
            hint="Back to the inbox now"
            onPress={() => performAndClose({ type: "bringConversationBackFromLater", conversationId: conversationId() })}
          />
        </If>
        <AddFromEmailPopover
          messageId={shown().messageId}
          subject={props.conversation.subject}
          onNote={noteAboutEmail}
          issuesToLink={props.conversation.issuesToLink}
          label="Add"
        />
        <View class="flex-1" />
        <If when={searchWords().length > 0 || (filters().people ?? []).length > 0 || filters().onlyWithAttachments}>
          <Text class="px-2 text-[12.5px] text-muted-foreground">
            {`${props.conversation.messages.filter(matchesFilters).length} of ${props.conversation.messages.length} messages match`}
          </Text>
        </If>
        <MoreMenu conversation={props.conversation} />
      </TitleBar>

      <View class="flex-1 flex-row">
        <Scroll class="flex-1">
          <View class="w-full gap-3 self-center px-8 pb-10 pt-6" style={{ maxWidth: READING_WIDTH + 64 }}>
            <View class="gap-1.5 pb-1">
              <If when={showsSeveralAccounts()}>
                <View class="flex-row items-center gap-1.5">
                  <View class="h-[7px] w-[7px] rounded-full" style={{ backgroundColor: props.conversation.accountColor }} />
                  <Text class="text-xs text-muted-foreground">{props.conversation.accountName}</Text>
                </View>
              </If>
              <View class="flex-row items-end gap-3">
                <Text role="header" class="flex-1 text-[28px] font-semibold leading-tight text-foreground" style={headingFont()}>
                  {props.conversation.subject}
                </Text>
                <If when={props.conversation.messages.length > 1}>
                  <Button
                    label={allOpen() ? "Fold all" : "Open all"}
                    look="quiet"
                    hint={`${props.conversation.messages.length} emails`}
                    onPress={() => openAllMessages(!allOpen())}
                  />
                </If>
              </View>
              <If when={hasLinked()}>
                <LinkedLine items={props.conversation.linked} />
              </If>
            </View>
            <If when={shown().bundle || shown().canUnsubscribe || shown().isUnsubscribed}>
              <BundleBar conversation={props.conversation} />
            </If>
            <Each of={props.conversation.messages} key={(message) => message.messageId}>
              {(message) => (
                <MessageBox
                  message={message()}
                  onBodyView={(view) => (bodyViews[message().messageId] = view)}
                />
              )}
            </Each>
            <Each of={props.conversation.outgoing} key={(reply) => reply.draftId}>
              {(reply) => <OutgoingBox reply={reply()} />}
            </Each>
            <ReplyBox conversation={props.conversation} />
          </View>
        </Scroll>
      </View>
    </View>
  );
}

/** A meeting the email invites to, found on this computer: Add puts it in the calendar. */
function MeetingCard(props: { meeting: MeetingInEmail }) {
  return (
    <View class="flex-row items-center gap-3 self-start rounded-(--radius) border border-border bg-background py-2 pl-3 pr-2">
      <Icon name="calendar" size={15} color="primary" />
      <View class="gap-px">
        <Text class="text-[13px] font-medium text-foreground">{props.meeting.title}</Text>
        <Text class="text-xs text-muted-foreground">
          {[props.meeting.whenLabel, props.meeting.location].filter(Boolean).join(" · ")}
        </Text>
      </View>
      <If
        when={!props.meeting.isInCalendar}
        else={<Text class="px-2 text-xs text-ok">In your calendar</Text>}
      >
        <Button label="Add to calendar" shortLabel="Add" icon="add" look="primary" onPress={() => addInvitationToCalendar(props.meeting.invitationId)} />
        <Button label="Ignore" look="quiet" onPress={() => ignoreInvitation(props.meeting.invitationId)} />
      </If>
    </View>
  );
}

/** The emails whose header shows everyone's name and address. */
const messagesWithAddresses = signal<string[]>([]);

/** One email of the conversation in its own box: folded, its sender and first
 * words; open, all of it with its own Reply and Forward. Pressing the names
 * shows everyone's address in their place (or hides it); the rest of the header folds it. */
function MessageBox(props: { message: ConversationMessage; onBodyView: (view: WebViewRef) => void }) {
  const message = () => props.message;
  const open = () => (messageIsOpen(message().messageId) ? openMessage(message().messageId) : null);
  const dimmed = () => !matchesFilters(message());
  const isSearchMatch = () => searchWords().length > 0 && !dimmed();
  const showsAddresses = () => open() !== null && messagesWithAddresses().includes(message().messageId);
  const addressLines = () => open()?.addressLines ?? [];
  const sender = () => addressLines().find((line) => line.label === "From")?.people.join(", ") ?? message().senderName;
  const otherLines = () => addressLines().filter((line) => line.label !== "From");
  const toggleAddresses = () => {
    const id = message().messageId;
    if (showsAddresses()) {
      messagesWithAddresses.set(messagesWithAddresses().filter((shown) => shown !== id));
      return;
    }
    if (!messageIsOpen(id)) toggleMessage(id);
    messagesWithAddresses.set([...messagesWithAddresses(), id]);
  };
  return (
    <View
      class={`overflow-hidden rounded-(--radius-card) border border-border bg-card shadow-sm ${dimmed() ? "opacity-40" : ""} ${isSearchMatch() ? "border-l-[3px] border-l-warn" : ""}`}
    >
      {/* The names and the rest of the header are side by side, not one inside
          the other, so pressing the names doesn't also fold the email. */}
      <View class="flex-row items-stretch">
        <BaseButton
          onPress={() => toggleMessage(message().messageId)}
          accessibilityLabel={`${message().isUnread ? "Unread. " : ""}${message().senderName}, ${message().timeLabel}${open() ? ", open" : ""}`}
          class="pb-3 pl-5 pr-3 pt-3.5"
        >
          <Avatar name={message().senderName} size={34} logo={open()?.brandLogo} />
        </BaseButton>
        <View class="min-w-0 flex-1 pt-3.5">
          <View class="flex-row items-stretch">
            <BaseButton
              onPress={toggleAddresses}
              accessibilityLabel={showsAddresses() ? "Hide the addresses" : "Show the addresses"}
              class="-mx-1 min-w-0 shrink flex-row items-center gap-1.5 overflow-hidden rounded-md px-1 hover:bg-hover"
            >
              <If when={message().isUnread}>
                <View accessibilityLabel="Unread" class="h-2 w-2 rounded-full bg-primary" />
              </If>
              <Text class="line-clamp-1 min-w-0 shrink text-[13.5px] text-foreground">
                <Text class="font-semibold">{showsAddresses() ? sender() : message().senderName}</Text>
              </Text>
            </BaseButton>
            <BaseButton
              onPress={() => toggleMessage(message().messageId)}
              accessibilityLabel={open() ? "Fold" : "Open"}
              class="flex-1 flex-row items-center justify-end gap-1.5 pl-3 pr-5"
            >
              <If when={open()?.senderIsVerified}>
                <View accessibilityLabel="Verified sender" class="flex-row">
                  <Icon name="verified" size={14} color="primary" />
                </View>
              </If>
              <If when={message().attachmentNames.length > 0}>
                <Icon name="attachment" size={13} color="faint" />
              </If>
              <Text class="text-[12px] text-faint">{open() ? message().dateLabel : message().timeLabel}</Text>
            </BaseButton>
          </View>
          <If
            when={open()}
            else={
              <BaseButton
                onPress={() => toggleMessage(message().messageId)}
                class="gap-1 pb-3 pr-5 pt-0.5"
              >
                <Text class="line-clamp-1 text-[13.5px] text-muted-foreground">{message().preview}</Text>
                <If when={message().attachmentNames.length > 0}>
                  <View class="pt-1">
                    <AttachmentPills names={message().attachmentNames} messageId={message().messageId} />
                  </View>
                </If>
              </BaseButton>
            }
          >
            <View class="flex-row items-stretch">
              <BaseButton
                onPress={toggleAddresses}
                accessibilityLabel={showsAddresses() ? "Hide the addresses" : "Show the addresses"}
                class="-mx-1 mb-3 mt-0.5 min-w-0 shrink gap-0.5 overflow-hidden rounded-md px-1 hover:bg-hover"
              >
                <If
                  when={showsAddresses()}
                  else={<Text class="line-clamp-1 min-w-0 shrink text-[13.5px] text-muted-foreground">{`to ${message().recipients}`}</Text>}
                >
                  <Each of={otherLines()} key={(line) => line.label}>
                    {(line) => (
                      <Text class="text-[13px] text-muted-foreground">{`${line().label.toLowerCase()} ${line().people.join(", ")}`}</Text>
                    )}
                  </Each>
                </If>
              </BaseButton>
              <BaseButton
                onPress={() => toggleMessage(message().messageId)}
                accessibilityLabel="Fold"
                class="min-h-[12px] flex-1"
              />
            </View>
          </If>
        </View>
      </View>
      <If when={open()}>{(shown) => <OpenMessage message={shown()} onBodyView={props.onBodyView} />}</If>
    </View>
  );
}

/** A reply whose Send was pressed, shown in the conversation right away:
 * sending, or not sent with what went wrong and a way to try again. */
function OutgoingBox(props: { reply: OutgoingReply }) {
  const reply = () => props.reply;
  const failed = () => reply().problem !== "";
  return (
    <View
      accessibilityLabel={failed() ? `Not sent: ${reply().problem}` : "Sending"}
      class={`overflow-hidden rounded-(--radius-card) border bg-card shadow-sm ${failed() ? "border-destructive" : "border-border"}`}
    >
      <View class="flex-row items-start gap-3 px-5 pb-3 pt-3.5">
        <Avatar name="Me" size={34} />
        <View class="flex-1 gap-0.5">
          <View class="flex-row items-center gap-1.5">
            <Text class="line-clamp-1 flex-1 text-[13.5px] font-semibold text-foreground">Me</Text>
            <Icon name={failed() ? "warning" : "sync"} size={13} color={failed() ? "destructive" : "faint"} />
            <Text class={`text-[12px] ${failed() ? "text-destructive" : "text-faint"}`}>
              {failed() ? "Not sent" : "Sending…"}
            </Text>
          </View>
          <Text class="line-clamp-2 text-[13.5px] text-muted-foreground">{reply().preview || `to ${reply().recipients}`}</Text>
          <If when={failed()}>
            <View class="gap-2 pt-1.5">
              <Text class="text-[12.5px] text-destructive">{reply().problem}</Text>
              <View class="flex-row gap-2">
                <Button
                  label="Try again"
                  look="confirm"
                  onPress={() => perform({ type: "sendDraft", draftId: reply().draftId })}
                />
                <Button label="Edit" look="quiet" onPress={() => openComposer(reply().draftId)} />
              </View>
            </View>
          </If>
        </View>
      </View>
    </View>
  );
}

/** The open email: warnings, attachments, the body, and what to do with it. */
/** Images from other websites wait until asked for, as they can tell the sender the email was read. */
function RemoteImagesBar(props: { message: ShownMessage }) {
  const messageId = () => props.message.messageId;
  return (
    <View class="flex-row items-center gap-2.5 rounded-(--radius) border border-border bg-background px-3 py-2">
      <If when={imagesAreLoadingIn(messageId())} else={<Icon name="image" size={15} color="muted-foreground" />}>
        <Icon name="sync" size={15} color="primary" />
      </If>
      <Text class={`flex-1 text-[12.5px] ${imagesFailedIn(messageId()) ? "text-destructive" : "text-muted-foreground"}`}>
        {imagesAreLoadingIn(messageId())
          ? "Loading images…"
          : imagesFailedIn(messageId())
            ? "Couldn't load the images. Check the connection and try again."
            : "Images are hidden, so the sender can't tell you opened this."}
      </Text>
      <If when={!imagesAreLoadingIn(messageId())}>
        <Button
          label={imagesFailedIn(messageId()) ? "Try again" : "Load images"}
          icon="image"
          onPress={() => loadImagesIn(messageId())}
        />
        <Button
          label={`Always for ${props.message.senderName}`}
          look="quiet"
          onPress={() => {
            perform({ type: "alwaysLoadImagesFromSender", senderAddress: props.message.senderAddress });
            loadImagesIn(messageId());
          }}
        />
      </If>
    </View>
  );
}

function OpenMessage(props: { message: ShownMessage; onBodyView: (view: WebViewRef) => void }) {
  const shown = () => props.message;
  return (
    <View class="gap-3 px-5 pb-3.5">
      <If when={shown().phishingHints.length > 0}>
        <View role="alert" class="gap-1 rounded-(--radius) border border-warn/40 bg-warn-soft px-3 py-2">
          <View class="flex-row items-center gap-2">
            <Icon name="warning" size={15} color="warn" />
            <Text class="text-[13px] font-semibold text-foreground">This email may not be from who it says</Text>
          </View>
          <Each of={shown().phishingHints}>
            {(hint) => <Text class="pl-[23px] text-[12.5px] text-muted-foreground">{hint()}</Text>}
          </Each>
        </View>
      </If>
      <If when={shown().attachmentNames.length > 0}>
        <AttachmentChips names={shown().attachmentNames} messageId={shown().messageId} />
      </If>
      <If when={shown().hasRemoteImages && !imagesAreLoadedIn(shown().messageId)}>
        <RemoteImagesBar message={shown()} />
      </If>
      <EmailBody html={pageForEmailBody(withSearchWordsMarked(bodyHtmlOf(shown())))} onView={props.onBodyView} />
      <If when={shown().meeting}>{(meeting) => <MeetingCard meeting={meeting()} />}</If>
      <View class="flex-row items-center gap-1 border-t border-border pt-2.5">
        <Button
          label="Reply to this email"
          shortLabel="Reply"
          icon="reply"
          look="quiet"
          onPress={() => writeEmail({ type: "reply", messageId: shown().messageId, toEveryone: false })}
        />
        <Button
          label="Reply to everyone on this email"
          shortLabel="Reply all"
          look="quiet"
          onPress={() => writeEmail({ type: "reply", messageId: shown().messageId, toEveryone: true })}
        />
        <Button
          label="Forward this email"
          shortLabel="Forward"
          icon="forward"
          look="quiet"
          onPress={() => writeEmail({ type: "forward", messageId: shown().messageId })}
        />
      </View>
    </View>
  );
}

/** The files attached to an email, easy to spot. */
function AttachmentChips(props: { names: string[]; messageId: string }) {
  return (
    <View class="flex-row flex-wrap items-center gap-1.5">
      <Each of={props.names}>
        {(name, index) => <AttachmentCard name={name()} messageId={props.messageId} index={index()} />}
      </Each>
      <If when={props.names.length > 1}>
        <Button
          label="Download all as a zip file"
          shortLabel="Download all"
          look="quiet"
          hint="Saves them in one zip file in Downloads"
          onPress={() => saveAttachmentsAsZip(props.messageId)}
        />
      </If>
    </View>
  );
}

/** Tells Scritto how tall the email is, now and whenever that changes. */
const REPORT_HEIGHT = `(() => {
  const email = document.getElementById("scritto-email");
  if (!email || !window.nsh) return;
  const report = () => window.nsh.postMessage(String(Math.ceil(email.getBoundingClientRect().bottom)));
  new ResizeObserver(report).observe(email);
  report();
})();`;

/** The email's own page, as tall as the email: it does not scroll by itself. */
function EmailBody(props: { html: string; onView: (view: WebViewRef) => void }) {
  const height = signal(48);
  let view: WebViewRef | undefined;
  let width = 0;
  const measure = async () => {
    try {
      const answer = await view?.evaluate(
        "Math.ceil(document.getElementById('scritto-email').getBoundingClientRect().bottom)",
        { timeout: 2000 },
      );
      const value = answer?.value;
      if (typeof value === "number" && value > 0 && Math.abs(value - height()) > 1) height.set(value);
    } catch {
      // The page went away or can't be read: it keeps the height it has.
    }
  };
  return (
    <View
      onLayout={({ bounds }) => {
        if (Math.abs(bounds.size.width - width) > 1) {
          width = bounds.size.width;
          measure();
        }
      }}
    >
      <WebView
        ref={(ref) => {
          view = ref;
          props.onView(ref);
        }}
        html={props.html}
        // Only Scritto's own measuring runs: the page's policy refuses every
        // script of the email, and the core took them out already.
        javaScriptEnabled
        injectedJavaScript={REPORT_HEIGHT}
        onMessage={({ data }) => {
          const value = Number(data);
          if (value > 0 && Math.abs(value - height()) > 1) height.set(value);
        }}
        scrollable={false}
        incognito
        allowNavigation={[]}
        onLoad={() => {
          measure();
          // Fonts and images can still change its height just after.
          setTimeout(measure, 300);
          setTimeout(measure, 1200);
        }}
        onError={(error) => {
          // A click on a link is a refused navigation: the link opens in the browser instead.
          const { code, url } = error as { code?: string; url?: string };
          if (code === "ERR_ACCESS_DENIED" && url?.match(/^(https?|mailto):/)) openUrl(url);
        }}
        style={{ height: height() }}
      />
    </View>
  );
}

/** Reply right here; Send puts it in the outbox like the composer's Send, with Undo.
 * A reply Claude Code or Codex drafted shows in grey until Tab or Use takes it. */
function ReplyBox(props: { conversation: ConversationScreen }) {
  // A fresh box for each email it answers.
  return (
    <Each of={[props.conversation.shownMessage.messageId]} key={(messageId) => messageId}>
      {(messageId) => <QuickReply conversation={props.conversation} messageId={messageId()} />}
    </Each>
  );
}

/** Replies to one email without leaving the conversation: who it goes out
 * from, the text with its styling and pictures, and files. The draft is only
 * made once there is something to keep (a file, or sending). A reply moved
 * here from its window carries on where it was. */
function QuickReply(props: { conversation: ConversationScreen; messageId: string }) {
  const text = createEmailEditor();
  const editor = text.session;
  const isEmpty = text.isEmpty;

  const senders = readReplySenders(props.messageId);
  const senderId = signal(senders.senderAddressId);
  const senderLabel = () =>
    senders.senderChoices.find((choice) => choice.senderAddressId === senderId())?.label ?? props.conversation.accountName;
  const attachments = signal<DraftAttachment[]>([]);
  let draftId: string | null = null;
  /** Whether the reply's signature and quote go below what is written. */
  const includesBelow = signal(true);
  /** Folded, the box is one line with Draft reply and Reply; it opens to write. */
  const isOpen = signal(false);
  const followUpAfterDays = signal(0);
  const theDraft = () => (draftId ??= startDraft({ type: "reply", messageId: props.messageId, toEveryone: false }));
  /** The signature and quote: the draft's, or what one will have. */
  const below = () => {
    if (!includesBelow()) return "";
    return draftId === null ? "" : (readDraftScreen(draftId)?.below ?? "");
  };

  effect(() => {
    const docked = dockedReplyFor(props.conversation.conversationId);
    if (!docked) return;
    untracked(() => {
      takeDockedReply(props.conversation.conversationId);
      const draft = readDraftScreen(docked.draftId);
      if (!draft) return;
      draftId = docked.draftId;
      includesBelow.set(draft.body.endsWith(`\n${draft.below}`));
      senderId.set(draft.senderAddressId);
      attachments.set(draft.attachments);
      editor.setContent(docked.doc as never, "json");
      isOpen.set(true);
      editor.focus();
    });
  });

  const shown = () => props.conversation.shownMessage;
  const suggested = () => props.conversation.suggestedReply;
  const isBeingDrafted = () => replyBeingDrafted()?.conversationId === props.conversation.conversationId;
  const useSuggestedReply = () => {
    editor.setContent(suggested()?.text ?? "");
    editor.focus();
  };
  // A draft asked for with Draft reply opens the box with its text in it.
  effect(() => {
    if (!suggested() || !isBeingDrafted()) return;
    untracked(() => {
      replyBeingDrafted.set(null);
      isOpen.set(true);
      useSuggestedReply();
    });
  });
  const open = () => {
    isOpen.set(true);
    editor.focus();
  };
  /** Puts the text, its styled version and the sender in the draft, the
   * signature (for the chosen sender) and quote below them. */
  const writeDraft = () => {
    const id = theDraft();
    const draft = readDraftScreen(id);
    if (!draft) return null;
    const written = editor.getText();
    const below = includesBelow() ? draft.below : "";
    saveDraft(id, {
      ...draft,
      senderAddressId: senderId(),
      body: below ? `${written}\n${below}` : written,
      followUpAfterDays: followUpAfterDays(),
    });
    // The core swaps the signature when the sender changed.
    const belowNow = includesBelow() ? (readDraftScreen(id)?.below ?? "") : "";
    saveDraftHtml(id, `${editor.getHTML()}${belowAsHtml(belowNow)}`);
    return id;
  };
  const clear = () => {
    draftId = null;
    isOpen.set(false);
    followUpAfterDays.set(0);
    includesBelow.set(true);
    attachments.set([]);
    editor.setContent("");
  };
  const send = () => {
    if (isEmpty() && attachments().length === 0) return;
    const suggestion = suggested();
    if (suggestion) discardDraft(suggestion.draftId);
    const id = writeDraft();
    if (!id) return;
    perform({ type: "sendDraft", draftId: id });
    clear();
  };
  const openInWindow = () => {
    if (isEmpty() && attachments().length === 0 && draftId === null) {
      writeEmail({ type: "reply", messageId: props.messageId, toEveryone: false });
      return;
    }
    const id = writeDraft();
    if (!id) return;
    openComposer(id);
    clear();
  };
  const attach = async () => {
    const id = theDraft();
    await attachFiles(id);
    attachments.set(readDraftScreen(id)?.attachments ?? []);
  };
  const attachDropped = (files: EmailFile[]) => {
    const id = theDraft();
    addFilesToDraft(id, files);
    attachments.set(readDraftScreen(id)?.attachments ?? []);
  };
  const drag = createDragState();
  /** What the folded part will hold: the draft's, or a preview of the quote before there is a draft. */
  const quotePreview = () => (includesBelow() ? below() || senders.below : "");
  const placeholder = () =>
    suggested()?.text ?? (shown().senderName === "Me" ? "Write a reply…" : `Reply to ${shown().senderName}…`);

  const replyTo = () => (shown().senderName === "Me" ? "Write a reply…" : `Reply to ${shown().senderName}…`);
  return (
    <If
      when={isOpen()}
      else={
        <View class="rounded-(--radius-card) border border-border bg-card shadow-sm">
          <View class="flex-row items-center gap-2 py-2 pl-3 pr-2">
            <BaseButton onPress={open} accessibilityLabel={replyTo()} class="flex-1 flex-row items-center gap-2.5 py-1">
              <Avatar name={shown().senderName} size={22} />
              <Text class="text-[13.5px] text-faint">{replyTo()}</Text>
            </BaseButton>
            <Button
              label={isBeingDrafted() ? `${replyBeingDrafted()!.appName} is drafting…` : "Draft reply"}
              icon="sparkle"
              hint="Claude Code or Codex writes a draft for you to check"
              onPress={() => draftReplyWithAiApp(props.conversation.conversationId)}
            />
            <Button label="Reply" look="primary" onPress={open} />
          </View>
          <If when={props.conversation.linked.length > 0}>
            <View class="flex-row items-center gap-1.5 border-t border-border px-4 py-2">
              <Icon name="link" size={13} color="faint" />
              <Text class="line-clamp-1 flex-1 text-xs text-muted-foreground">
                {`A draft would use ${props.conversation.linked.map((item) => item.title).join(", ")}`}
              </Text>
            </View>
          </If>
        </View>
      }
    >
    <View
      class="rounded-(--radius-card) border border-border bg-card shadow-sm"
      onFileDragEnter={drag.enter}
      onFileDragLeave={drag.leave}
      onFileDrop={async (drop) => {
        drag.end();
        attachDropped(await droppedFiles(drop));
      }}
    >
      <View class="flex-row items-center gap-2 border-b border-border px-3 py-2">
        <Text class="text-[12.5px] text-muted-foreground">From</Text>
        <SenderPicker
          label={senderLabel()}
          choices={senders.senderChoices}
          onChoose={(id) => senderId.set(id)}
        />
        <View class="flex-1" />
        <EditorButton label="Open in a window" icon="popOut" onPress={openInWindow} />
      </View>
      <View class="border-b border-border px-2 py-1">
        <FormattingButtons editor={text} onAttach={attach} />
      </View>
      <View class="px-3 pt-2">
        <EmailTextEditor editor={text} drag={drag} label="Reply" placeholder={placeholder()} onFiles={attachDropped} />
        <QuotedBelow below={quotePreview()} onRemove={() => includesBelow.set(false)} />
      </View>
      <View class="px-3 pt-1">
        <AttachDropZone
          drag={drag}
          onFiles={attachDropped}
        />
      </View>
      <If when={suggested() && isEmpty() ? suggested() : null}>
        {(suggestion) => (
          <View class="flex-row items-center gap-1.5 px-3 pb-1">
            <Text class="flex-1 text-[12.5px] text-muted-foreground">{`Draft from ${suggestion().suggestedBy}`}</Text>
            <Button label="Use the draft" shortLabel="Use" look="quiet" onPress={useSuggestedReply} />
            <Button label="Drop the draft" shortLabel="Drop" look="quiet" onPress={() => discardDraft(suggestion().draftId)} />
          </View>
        )}
      </If>
      <View class="flex-row items-end gap-2 px-3 pb-2 pt-1">
        <View class="flex-1" style={{ minWidth: 0 }}>
          <DraftAttachmentChips
            attachments={attachments()}
            onRemove={(attachment) => {
              removeAttachment(attachment.attachmentId);
              attachments.set(attachments().filter((other) => other.attachmentId !== attachment.attachmentId));
            }}
          />
        </View>
        <Menu
          popupClass={`${MENU_POPUP_CLASS} min-w-[300px]`}
          placement="top"
          offset={4}
          trigger={
            <PopupTrigger
              label={FOLLOW_UP_CHOICES.find((choice) => choice.days === followUpAfterDays())?.shortLabel ?? ""}
              icon="later"
              look="quiet"
            />
          }
        >
          <Each of={FOLLOW_UP_CHOICES}>
            {(choice) => <TextMenuItem label={choice().label} onSelect={() => followUpAfterDays.set(choice().days)} />}
          </Each>
        </Menu>
        <Button label="Send" look="confirm" onPress={send} hint="Undo is possible for a few seconds" />
      </View>
    </View>
    </If>
  );
}

/** The address a reply goes out from, drawn as a field so it reads as a choice. */
function SenderPicker(props: { label: string; choices: SenderChoice[]; onChoose: (senderAddressId: string) => void }) {
  const field = (
    <View
      accessibilityLabel={`From ${props.label}`}
      class="h-7 flex-row items-center gap-1.5 rounded-md border border-border bg-background px-2 hover:bg-hover"
      style={{ flexShrink: 1, minWidth: 0 }}
    >
      <Text class="text-[12.5px] font-medium text-foreground" style={{ flexShrink: 1, minWidth: 0 }}>
        {props.label}
      </Text>
      <If when={props.choices.length > 1}>
        <Icon name="chevronDown" size={13} color="muted-foreground" />
      </If>
    </View>
  );
  return (
    <If when={props.choices.length > 1} else={field}>
      <Menu popupClass={`${MENU_POPUP_CLASS} min-w-[280px]`} offset={4} trigger={field}>
        <Each of={props.choices} key={(choice) => choice.senderAddressId}>
          {(choice) => <TextMenuItem label={choice().label} onSelect={() => props.onChoose(choice().senderAddressId)} />}
        </Each>
      </Menu>
    </If>
  );
}

/** What is used less: reply to everyone, forward, unread and trash. */
function MoreMenu(props: { conversation: ConversationScreen }) {
  const conversationId = () => props.conversation.conversationId;
  const messageId = () => props.conversation.shownMessage.messageId;
  return (
    <Menu
      popupClass={`${MENU_POPUP_CLASS} min-w-[200px]`}
      offset={4}
      align="end"
      trigger={<PopupTrigger label="More" icon="more" look="quiet" hideLabel />}
    >
      <TextMenuItem label="Reply to everyone" onSelect={() => writeEmail({ type: "reply", messageId: messageId(), toEveryone: true })} />
      <TextMenuItem label="Forward" onSelect={() => writeEmail({ type: "forward", messageId: messageId() })} />
      <TextMenuItem
        label="Mark as unread"
        onSelect={() => performAndClose({ type: "markConversationAsUnread", conversationId: conversationId() })}
      />
      <TextMenuItem
        label="Move to Trash"
        onSelect={() => performAndClose({ type: "moveConversationToTrash", conversationId: conversationId() })}
      />
    </Menu>
  );
}

/** The text the person selected in the email, or nothing where it can't be read. */
async function selectedTextIn(bodyView: WebViewRef | undefined) {
  try {
    const { value } = (await bodyView?.evaluate("String(window.getSelection())", { timeout: 1000 })) ?? { value: "" };
    return typeof value === "string" ? value : "";
  } catch {
    return "";
  }
}
