// One conversation, drawn over the list it was opened from. Back (or Esc)
// returns. Its messages are cards, oldest first: the shown one open, the others
// folded; a reply box sits at the bottom.
import { openUrl, Scroll, signal, Text, View, WebView, type WebViewRef } from "nsh";
import { Button as BaseButton, Input, Menu } from "nsh/base";
import type { ConversationMessage } from "../core-types/ConversationMessage";
import type { ConversationScreen } from "../core-types/ConversationScreen";
import type { PlanLink } from "../core-types/PlanLink";
import {
  closeConversation,
  goToPage,
  imagesAreLoaded,
  loadImages,
  page,
  perform,
  performAndClose,
  readDraftScreen,
  saveDraft,
  showEvent,
  showMessageInConversation,
  shownBodyHtml,
  showTodo,
  startDraft,
  type Page,
  showNote,
  startNote,
} from "../store";
import { BundleBar } from "../BundleBar";
import { writeEmail } from "../Composer";
import { LaterPopover } from "../LaterPopover";
import { EventFromEmailPopover, ReminderFromEmailPopover, TodoFromEmailPopover } from "../PlanPopovers";
import { ChipButton } from "../ui/Chip";
import { Avatar } from "../ui/Avatar";
import { Button, PopupTrigger, ToolbarDivider } from "../ui/Button";
import { Icon } from "../ui/Icon";
import { COLUMN_WIDTH, headingFont } from "../ui/Layout";
import { MENU_POPUP_CLASS, TextMenuItem } from "../ui/TextMenuItem";

// No scripts, no network: images and styles only from the email itself
// (remote images are put in by the core once the person allows them).
function pageForEmailBody(bodyHtml: string) {
  return `<!doctype html><html><head><meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline'">
<style>
  :root { color-scheme: light dark; }
  html, body { margin: 0; background: transparent; }
  body { padding: 4px 0 32px; font: 14px/1.6 -apple-system, system-ui, sans-serif; overflow-wrap: anywhere; }
  img { max-width: 100%; height: auto; }
  a { color: #2f6bff; }
</style></head><body>${bodyHtml}</body></html>`;
}

const BACK_LABELS: Record<Page, string> = {
  today: "Today",
  inbox: "Inbox",
  later: "Later",
  todo: "To-do",
  calendar: "Calendar",
  notes: "Notes",
  connections: "Back",
  addAccount: "Back",
  senderAddresses: "Back",
  rules: "Rules",
  settings: "Back",
  archivedAccount: "Back",
};

export function ConversationPage(props: { conversation: ConversationScreen }) {
  const conversationId = () => props.conversation.conversationId;
  const shown = () => props.conversation.shownMessage;
  const shownIndex = () => props.conversation.messages.findIndex((message) => message.isShown);
  const messagesBefore = () => props.conversation.messages.slice(0, shownIndex());
  const messagesAfter = () => props.conversation.messages.slice(shownIndex() + 1);
  let bodyView: WebViewRef | undefined;
  const noteAboutEmail = async () => {
    startNote(shown().messageId, await selectedTextIn(bodyView));
  };
  return (
    <View class="absolute inset-0 bg-card">
      <View class="h-[50px] flex-row items-center gap-0.5 border-b border-border px-4">
        <Button
          label={BACK_LABELS[page()]}
          icon="back"
          look="quiet"
          hint="Back to the list (Esc)"
          onPress={closeConversation}
        />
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
        <TodoFromEmailPopover messageId={shown().messageId} subject={props.conversation.subject} />
        <EventFromEmailPopover messageId={shown().messageId} subject={props.conversation.subject} />
        <ReminderFromEmailPopover messageId={shown().messageId} subject={props.conversation.subject} />
        <Button label="Note" icon="note" look="quiet" hint="A note about this email; a passage you selected is quoted in it" onPress={noteAboutEmail} />
        <View class="flex-1" />
        <MoreMenu conversation={props.conversation} />
      </View>

      <View class="w-full flex-1 self-center gap-2.5 px-6 pb-5 pt-5" style={{ maxWidth: COLUMN_WIDTH + 48 }}>
        <View class="gap-1.5">
          <View class="flex-row items-center gap-1.5">
            <View class="h-[7px] w-[7px] rounded-full" style={{ backgroundColor: props.conversation.accountColor }} />
            <Text class="text-xs text-muted-foreground">{props.conversation.accountName}</Text>
          </View>
          <Text role="header" class="text-[22px] font-semibold text-foreground" style={headingFont()}>
            {props.conversation.subject}
          </Text>
        </View>
        <If when={props.conversation.links.length > 0}>
          <View class="flex-row flex-wrap gap-1.5">
            <Each of={props.conversation.links} key={(link) => `${link.kind}:${link.id}`}>
              {(link) => <PlanLinkChip link={link()} />}
            </Each>
          </View>
        </If>
        <If when={messagesBefore().length > 0}>
          <Scroll class="max-h-[168px] flex-none">
            <View class="gap-2.5">
              <Each of={messagesBefore()} key={(message) => message.messageId}>
                {(message) => <FoldedMessage message={message()} />}
              </Each>
            </View>
          </Scroll>
        </If>
        <View class="flex-1 rounded-xl border border-border">
          <ShownMessageHeader conversation={props.conversation} />
          <View class="flex-1 px-3.5">
            <WebView
              ref={(view) => (bodyView = view)}
              html={pageForEmailBody(shownBodyHtml())}
              javaScriptEnabled={false}
              incognito
              allowNavigation={[]}
              onError={(error) => {
                // A click on a link is a refused navigation: the link opens in the browser instead.
                const { code, url } = error as { code?: string; url?: string };
                if (code === "ERR_ACCESS_DENIED" && url?.match(/^(https?|mailto):/)) openUrl(url);
              }}
              class="flex-1"
            />
          </View>
        </View>
        <Each of={messagesAfter()} key={(message) => message.messageId}>
          {(message) => <FoldedMessage message={message()} />}
        </Each>
        <ReplyBox conversation={props.conversation} />
      </View>
    </View>
  );
}

/** Who wrote the shown message, and what to know before reading it. */
function ShownMessageHeader(props: { conversation: ConversationScreen }) {
  const shown = () => props.conversation.shownMessage;
  return (
    <View class="gap-2.5 px-3.5 pb-2 pt-3">
      <View class="flex-row items-center gap-2.5">
        <Avatar name={shown().senderName} size={32} logo={shown().brandLogo} />
        <View class="flex-1 gap-px">
          <View class="flex-row items-center gap-1">
            <Text class="line-clamp-1 text-[13.5px] text-foreground">
              <Text class="font-semibold">{shown().senderName}</Text>
              <Text class="text-muted-foreground">{`  ${shown().senderAddress}`}</Text>
            </Text>
            <If when={shown().senderIsVerified}>
              <View accessibilityLabel="Verified sender" class="flex-row">
                <Icon name="verified" size={14} color="primary" />
              </View>
            </If>
          </View>
          <Text class="line-clamp-1 text-xs text-muted-foreground">{`to ${shown().recipients}`}</Text>
        </View>
        <Text class="text-xs text-faint">{shown().dateLabel}</Text>
      </View>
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
        <View class="flex-row flex-wrap gap-1.5">
          <Each of={shown().attachmentNames}>
            {(name) => (
              <View class="flex-row items-center gap-2 rounded-[10px] border border-border bg-background px-3 py-1.5">
                <Icon name="attachment" size={14} />
                <Text class="text-[13px] text-foreground">{name()}</Text>
              </View>
            )}
          </Each>
        </View>
      </If>
      <If when={shown().bundle || shown().canUnsubscribe || shown().isUnsubscribed}>
        <BundleBar conversation={props.conversation} />
      </If>
      <If when={shown().hasRemoteImages && !imagesAreLoaded()}>
        <View class="flex-row items-center gap-2 rounded-(--radius) bg-background px-3 py-1.5">
          <Icon name="image" size={15} />
          <Text class="flex-1 text-[12.5px] text-muted-foreground">Images from other websites are hidden.</Text>
          <Button label="Load images" onPress={loadImages} />
          <Button
            label="Always for this sender"
            look="quiet"
            onPress={() => perform({ type: "alwaysLoadImagesFromSender", senderAddress: shown().senderAddress })}
          />
        </View>
      </If>
    </View>
  );
}

/** A message of the conversation other than the shown one: pressing it shows it. */
function FoldedMessage(props: { message: ConversationMessage }) {
  return (
    <BaseButton
      onPress={() => showMessageInConversation(props.message.messageId)}
      accessibilityLabel={`${props.message.senderName}, ${props.message.timeLabel}`}
      class="flex-row items-center gap-2.5 rounded-xl border border-border px-3.5 py-2.5 hover:bg-hover"
    >
      <Avatar name={props.message.senderName} size={32} />
      <View class="flex-1 gap-px">
        <Text class={`line-clamp-1 text-[13.5px] text-foreground ${props.message.isUnread ? "font-semibold" : "font-medium"}`}>
          {props.message.senderName}
        </Text>
        <Text class="line-clamp-1 text-[12.5px] text-muted-foreground">{props.message.preview}</Text>
      </View>
      <Text class="text-xs text-faint">{props.message.timeLabel}</Text>
    </BaseButton>
  );
}

/** Reply right here; Send puts it in the outbox like the composer's Send, with Undo. */
function ReplyBox(props: { conversation: ConversationScreen }) {
  const typed = signal("");
  const shown = () => props.conversation.shownMessage;
  const send = () => {
    if (!typed().trim()) return;
    const draftId = startDraft({ type: "reply", messageId: shown().messageId, toEveryone: false });
    const draft = readDraftScreen(draftId);
    if (!draft) return;
    saveDraft(draftId, { ...draft, body: `${typed()}\n${draft.body}` });
    perform({ type: "sendDraft", draftId });
    typed.set("");
  };
  return (
    <View class="gap-1.5 rounded-xl border border-border bg-card px-3 py-2.5 shadow-sm">
      <Input
        value={typed()}
        onChange={({ value }) => typed.set(value)}
        multiline
        placeholder={shown().senderName === "Me" ? "Write a reply…" : `Reply to ${shown().senderName}…`}
        accessibilityLabel="Reply"
        class="min-h-[64px] text-[14px] text-foreground placeholder:text-faint"
      />
      <View class="flex-row items-center gap-1.5">
        <Text class="flex-1 text-[12.5px] text-muted-foreground">{`from ${props.conversation.accountName}`}</Text>
        <Button
          label="Open in a window"
          look="quiet"
          hint="Reply with the full composer (R)"
          onPress={() => writeEmail({ type: "reply", messageId: shown().messageId, toEveryone: false })}
        />
        <Button label="Send" look="confirm" onPress={send} />
      </View>
    </View>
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

const PLAN_LINK_ICONS = { todo: "todo", event: "calendar", reminder: "bell", note: "note" } as const;

/** A to-do, event, reminder or note made from this email: pressing it opens it. */
function PlanLinkChip(props: { link: PlanLink }) {
  const open = () => {
    if (props.link.kind === "todo") showTodo(props.link.id);
    if (props.link.kind === "event") showEvent(props.link.id);
    if (props.link.kind === "reminder") goToPage("calendar");
    if (props.link.kind === "note") showNote(props.link.id);
  };
  return (
    <ChipButton
      label={props.link.label}
      icon={PLAN_LINK_ICONS[props.link.kind as keyof typeof PLAN_LINK_ICONS]}
      dotColour={props.link.kind === "event" ? props.link.colour : undefined}
      look="set"
      onPress={open}
    />
  );
}
