// Scritto NSH sample: the same screens as the SwiftUI and GTK4 samples, one
// TSX UI drawn with AppKit on macOS and GTK 4 on Linux, over the same Rust core.
import { keymap, mount, Text, View } from "nsh";
import { Button } from "nsh/base";
import { Window } from "nsh/desktop";
import { InboxPage } from "./src/inbox";
import { MessagePage } from "./src/message";
import { close, go, inbox, opened, page, send, version, type Page } from "./src/store";
import { TodayPage } from "./src/today";

keymap.bind("mod+1", () => go("today"));
keymap.bind("mod+2", () => go("inbox"));
keymap.bind("escape", () => close());
keymap.bind("mod+r", () => {
  const m = opened();
  if (m) {
    send({ type: "markReplied", id: m.summary.id });
    close();
  }
});

function NavItem(props: { label: string; glyph: string; target: Page; badge?: number }) {
  const selected = () => page() === props.target;
  return (
    <Button
      onPress={() => go(props.target)}
      selected={selected()}
      accessibilityLabel={props.badge ? `${props.label}, ${props.badge} unread` : props.label}
      class="flex-row items-center gap-2 h-7 px-2 rounded-md hover:bg-hover selected:bg-selection"
    >
      <Text class="text-primary w-4 text-center" accessibilityElementsHidden>{props.glyph}</Text>
      <Text class="text-sidebar-foreground flex-1 text-[13px]">{props.label}</Text>
      <If when={props.badge}>
        <Text class="text-muted-foreground text-xs">{String(props.badge)}</Text>
      </If>
    </Button>
  );
}

function App() {
  return (
    <View class="flex-1 flex-row bg-background">
      <View class="w-[210px] bg-sidebar border-r border-border px-2.5 pt-3 pb-3 gap-0.5 max-[640px]:hidden">
        <NavItem label="Today" glyph="☀" target="today" />
        <NavItem label="Inbox" glyph="▭" target="inbox" badge={inbox().unread} />
        <View class="flex-1" />
        <Text class="text-faint text-[10px] px-1">{`${version} · NSH`}</Text>
      </View>
      <View class="flex-1">
        <If when={page() === "today"} else={<InboxPage />}>
          <TodayPage />
        </If>
        <If when={opened()}>{(m) => <MessagePage message={m()} />}</If>
      </View>
    </View>
  );
}

mount(() => (
  <Window id="main" title="Scritto sample (NSH)" defaultSize={{ width: 1040, height: 720 }} minSize={{ width: 420, height: 480 }}>
    <App />
  </Window>
));
