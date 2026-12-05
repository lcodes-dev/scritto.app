// One conversation, drawn over the list it was opened from. Back (or Esc)
// returns. Its messages are listed oldest first; the shown one's body is below.
import { openUrl, Text, View, WebView } from "nsh";
import { Button as BaseButton } from "nsh/base";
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
  showEvent,
  showMessageInConversation,
  shownBodyHtml,
  showTodo,
  type Page,
} from "../store";
import { BundleBar } from "../BundleBar";
import { writeEmail } from "../Composer";
import { LaterPopover } from "../LaterPopover";
import { EventFromEmailPopover, ReminderFromEmailPopover, TodoFromEmailPopover } from "../PlanPopovers";
import { ChipButton } from "../ui/Chip";
import { Avatar } from "../ui/Avatar";
import { Button, ToolbarDivider } from "../ui/Button";
import { Icon } from "../ui/Icon";
import { COLUMN_WIDTH } from "../ui/Layout";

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
  addAccount: "Back",
  senderAddresses: "Back",
  rules: "Rules",
  settings: "Back",
  archivedAccount: "Back",
};

export function ConversationPage(props: { conversation: ConversationScreen }) {
  const conversationId = () => props.conversation.conversationId;
  const shown = () => props.conversation.shownMessage;
  return (
    <View class="absolute inset-0 bg-card">
      <View class="h-[50px] flex-row items-center gap-1 border-b border-border px-4">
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
        <Button
          label="Unread"
          icon="unread"
          look="quiet"
          hint="Mark as unread (U)"
          onPress={() => performAndClose({ type: "markConversationAsUnread", conversationId: conversationId() })}
        />
        <Button
          label="Trash"
          icon="trash"
          look="quiet"
          hint="Move to Trash"
          onPress={() => performAndClose({ type: "moveConversationToTrash", conversationId: conversationId() })}
        />
        <ToolbarDivider />
        <Button
          label="Reply"
          icon="reply"
          look="quiet"
          hint="Reply (R)"
          onPress={() => writeEmail({ type: "reply", messageId: shown().messageId, toEveryone: false })}
        />
        <Button
          label="Reply all"
          look="quiet"
          hint="Reply to everyone (A)"
          onPress={() => writeEmail({ type: "reply", messageId: shown().messageId, toEveryone: true })}
        />
        <Button
          label="Forward"
          icon="forward"
          look="quiet"
          hint="Forward (F)"
          onPress={() => writeEmail({ type: "forward", messageId: shown().messageId })}
        />
        <ToolbarDivider />
        <TodoFromEmailPopover messageId={shown().messageId} subject={props.conversation.subject} />
        <EventFromEmailPopover messageId={shown().messageId} subject={props.conversation.subject} />
        <ReminderFromEmailPopover messageId={shown().messageId} subject={props.conversation.subject} />
      </View>

      <View class="w-full self-center gap-2.5 px-6 pb-2 pt-5" style={{ maxWidth: COLUMN_WIDTH + 48 }}>
        <View class="flex-row items-center gap-1.5">
          <View class="h-[7px] w-[7px] rounded-full" style={{ backgroundColor: props.conversation.accountColor }} />
          <Text class="text-xs text-muted-foreground">{props.conversation.accountName}</Text>
        </View>
        <Text role="header" class="text-[22px] font-semibold text-foreground">
          {props.conversation.subject}
        </Text>
        <If when={props.conversation.links.length > 0}>
          <View class="flex-row flex-wrap gap-1.5">
            <Each of={props.conversation.links} key={(link) => `${link.kind}:${link.id}`}>
              {(link) => <PlanLinkChip link={link()} />}
            </Each>
          </View>
        </If>
        <If when={props.conversation.messages.length > 1}>
          <View class="overflow-hidden rounded-xl border border-border">
            <Each of={props.conversation.messages} key={(message) => message.messageId}>
              {(message) => <MessageRow message={message()} />}
            </Each>
          </View>
        </If>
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
                <View class="flex-row items-center gap-1.5 rounded-(--radius) border border-border bg-background px-2.5 py-1">
                  <Icon name="attachment" size={13} />
                  <Text class="text-[12.5px] text-foreground">{name()}</Text>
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

      <View class="w-full flex-1 self-center px-6" style={{ maxWidth: COLUMN_WIDTH + 48 }}>
        <WebView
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
  );
}

function MessageRow(props: { message: ConversationMessage }) {
  return (
    <BaseButton
      onPress={() => showMessageInConversation(props.message.messageId)}
      selected={props.message.isShown}
      accessibilityLabel={`${props.message.senderName}, ${props.message.timeLabel}`}
      class="flex-row items-center gap-2.5 border-t border-border px-3 py-1.5 first:border-t-0 hover:bg-hover selected:bg-selected"
    >
      <Text class={`w-32 line-clamp-1 text-[13px] text-foreground ${props.message.isUnread ? "font-semibold" : ""}`}>
        {props.message.senderName}
      </Text>
      <Text class="line-clamp-1 flex-1 text-[12.5px] text-muted-foreground">{props.message.preview}</Text>
      <Text class="text-xs text-faint">{props.message.timeLabel}</Text>
    </BaseButton>
  );
}

const PLAN_LINK_ICONS = { todo: "todo", event: "calendar", reminder: "bell" } as const;

/** A to-do, event or reminder made from this email: pressing it opens it. */
function PlanLinkChip(props: { link: PlanLink }) {
  const open = () => {
    if (props.link.kind === "todo") showTodo(props.link.id);
    if (props.link.kind === "event") showEvent(props.link.id);
    if (props.link.kind === "reminder") goToPage("calendar");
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
