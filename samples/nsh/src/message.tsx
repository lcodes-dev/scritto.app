// The email, shown on top of the list. Back (or Esc) returns to the list.
import { Text, View, WebView } from "nsh";
import { Button } from "nsh/base";
import { close, page, send, type MessageDetail } from "./store";
import { Avatar, Chip, MAX_COLUMN, Plain } from "./ui";

// JavaScript off, no remote loads (strict CSP: no tracking pixels), follows
// light/dark like the Swift and GTK samples.
function page_html(body: string) {
  return `<!doctype html><html><head><meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline'">
<style>
  :root { color-scheme: light dark; }
  html, body { background: transparent; }
  body { margin: 8px 0 24px; font: 14px/1.6 -apple-system, system-ui, sans-serif; }
  @media (prefers-color-scheme: dark) { [style*="background"] { color: #1d1d1f; } }
</style></head><body>${body}</body></html>`;
}

export function MessagePage(props: { message: MessageDetail }) {
  const m = () => props.message;
  const s = () => props.message.summary;
  return (
    <View class="absolute inset-0 bg-background">
      <View class="flex-row items-center gap-2 px-5 py-2.5 border-b border-border">
        <Button onPress={close} accessibilityHint="Back to the list (Esc)" class="px-1.5 py-1 rounded-md hover:bg-hover">
          <Text class="text-primary">{`‹ ${page() === "today" ? "Today" : "Inbox"}`}</Text>
        </Button>
        <View class="flex-1" />
        <Plain label="Later" onPress={() => {}} />
        <Plain
          label="Mark replied"
          hint="Also ticks the linked to-do and reminder (Ctrl/⌘ R)"
          onPress={() => {
            send({ type: "markReplied", id: s().id });
            close();
          }}
        />
      </View>

      <View class="w-full self-center px-7 pt-5 pb-2 gap-2.5" style={{ maxWidth: MAX_COLUMN + 56 }}>
        <Text class="text-foreground text-[22px] font-semibold" accessibilityRole="header">{s().subject}</Text>
        <View class="flex-row items-center gap-2.5">
          <Avatar name={s().fromName} />
          <View class="flex-1 gap-px">
            <Text class="text-foreground">
              <Text class="font-semibold">{`${s().fromName}  `}</Text>
              <Text class="text-muted-foreground">{s().fromAddress}</Text>
            </Text>
            <Text class="text-muted-foreground text-xs">{`to ${m().to.join(", ")}`}</Text>
          </View>
          <Text class="text-faint text-xs">{m().dateLabel}</Text>
        </View>
        <If when={s().linkedTodo}>
          <Chip text={s().linkedTodo!} />
        </If>
      </View>

      <View class="flex-1 w-full self-center px-7" style={{ maxWidth: MAX_COLUMN + 56 }}>
        <WebView html={page_html(m().htmlBody)} javaScriptEnabled={false} incognito class="flex-1" />
      </View>
    </View>
  );
}
