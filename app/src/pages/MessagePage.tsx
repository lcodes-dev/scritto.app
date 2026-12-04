// One email, drawn over the list it was opened from. Back (or Esc) returns.
import { openUrl, Text, View, WebView } from "nsh";
import type { MessageScreen } from "../core-types/MessageScreen";
import { closeMessage, page, performAndClose } from "../store";
import { Avatar } from "../ui/Avatar";
import { Button, ToolbarDivider } from "../ui/Button";
import { Icon } from "../ui/Icon";
import { COLUMN_WIDTH } from "../ui/Layout";

// No scripts, no network: images and styles only from the email itself.
function pageForEmailBody(bodyHtml: string) {
  return `<!doctype html><html><head><meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data: cid:; style-src 'unsafe-inline'">
<style>
  :root { color-scheme: light dark; }
  html, body { margin: 0; background: transparent; }
  body { padding: 4px 0 32px; font: 14px/1.6 -apple-system, system-ui, sans-serif; overflow-wrap: anywhere; }
  img { max-width: 100%; height: auto; }
  a { color: #2f6bff; }
</style></head><body>${bodyHtml}</body></html>`;
}

export function MessagePage(props: { message: MessageScreen }) {
  const messageId = () => props.message.messageId;
  return (
    <View class="absolute inset-0 bg-card">
      <View class="h-[50px] flex-row items-center gap-1 border-b border-border px-4">
        <Button
          label={page() === "today" ? "Today" : "Inbox"}
          icon="back"
          look="quiet"
          hint="Back to the list (Esc)"
          onPress={closeMessage}
        />
        <ToolbarDivider />
        <If when={props.message.isInInbox}>
          <Button label="Done" icon="done" look="quiet" hint="Archive (E)" onPress={() => performAndClose({ type: "archiveMessage", messageId: messageId() })} />
        </If>
        <Button label="Unread" icon="unread" look="quiet" hint="Mark as unread (U)" onPress={() => performAndClose({ type: "markMessageAsUnread", messageId: messageId() })} />
        <Button label="Trash" icon="trash" look="quiet" hint="Move to Trash" onPress={() => performAndClose({ type: "moveMessageToTrash", messageId: messageId() })} />
      </View>

      <View class="w-full self-center gap-2.5 px-6 pb-2 pt-5" style={{ maxWidth: COLUMN_WIDTH + 48 }}>
        <View class="flex-row items-center gap-1.5">
          <View class="h-[7px] w-[7px] rounded-full" style={{ backgroundColor: props.message.accountColor }} />
          <Text class="text-xs text-muted-foreground">{props.message.accountName}</Text>
        </View>
        <Text role="header" class="text-[22px] font-semibold text-foreground">
          {props.message.subject}
        </Text>
        <View class="flex-row items-center gap-2.5">
          <Avatar name={props.message.senderName} size={32} />
          <View class="flex-1 gap-px">
            <Text class="line-clamp-1 text-[13.5px] text-foreground">
              <Text class="font-semibold">{props.message.senderName}</Text>
              <Text class="text-muted-foreground">{`  ${props.message.senderAddress}`}</Text>
            </Text>
            <Text class="line-clamp-1 text-xs text-muted-foreground">{`to ${props.message.recipients}`}</Text>
          </View>
          <Text class="text-xs text-faint">{props.message.dateLabel}</Text>
        </View>
        <If when={props.message.attachmentNames.length > 0}>
          <View class="flex-row flex-wrap gap-1.5">
            <Each of={props.message.attachmentNames}>
              {(name) => (
                <View class="flex-row items-center gap-1.5 rounded-(--radius) border border-border bg-background px-2.5 py-1">
                  <Icon name="attachment" size={13} />
                  <Text class="text-[12.5px] text-foreground">{name()}</Text>
                </View>
              )}
            </Each>
          </View>
        </If>
      </View>

      <View class="w-full flex-1 self-center px-6" style={{ maxWidth: COLUMN_WIDTH + 48 }}>
        <WebView
          html={pageForEmailBody(props.message.bodyHtml)}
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
