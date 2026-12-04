// The window: a sidebar with the pages, the page itself, and an open email on top.
import { keymap, mount, Text, View } from "nsh";
import { Button as BaseButton } from "nsh/base";
import { Window } from "nsh/desktop";
import { ConfirmationToast } from "./src/ConfirmationToast";
import { InboxPage } from "./src/pages/InboxPage";
import { MessagePage } from "./src/pages/MessagePage";
import { TodayPage } from "./src/pages/TodayPage";
import {
  closeMessage,
  goToPage,
  inbox,
  keepScreensUpToDate,
  message,
  page,
  perform,
  today,
  type Page,
} from "./src/store";
import { Icon, type IconName } from "./src/ui/Icon";

keymap.bind("mod+1", () => goToPage("today"));
keymap.bind("mod+2", () => goToPage("inbox"));
keymap.bind("escape", closeMessage);
keymap.bind("mod+z", () => perform({ type: "undoLastAction" }));
keymap.bind("e", () => {
  const shown = message();
  if (!shown?.isInInbox) return;
  perform({ type: "archiveMessage", messageId: shown.messageId });
  closeMessage();
});
keymap.bind("u", () => {
  const shown = message();
  if (!shown) return;
  perform({ type: "markMessageAsUnread", messageId: shown.messageId });
  closeMessage();
});

keepScreensUpToDate();

function SidebarItem(props: { label: string; icon: IconName; target: Page; count: number }) {
  const selected = () => page() === props.target;
  return (
    <BaseButton
      onPress={() => goToPage(props.target)}
      selected={selected()}
      accessibilityLabel={props.count ? `${props.label}, ${props.count}` : props.label}
      class="h-8 flex-row items-center gap-2.5 rounded-(--radius) px-2.5 hover:bg-hover focus-visible:bg-hover selected:bg-selected"
    >
      <Icon name={props.icon} color={selected() ? "foreground" : "muted-foreground"} />
      <Text class={`flex-1 text-[13.5px] text-sidebar-foreground ${selected() ? "font-semibold" : ""}`}>
        {props.label}
      </Text>
      <If when={props.count > 0}>
        <Text class="text-xs text-faint">{String(props.count)}</Text>
      </If>
    </BaseButton>
  );
}

function Sidebar() {
  const thingsNeedingYou = () => today().needsYou.reduce((sum, section) => sum + section.rows.length, 0);
  return (
    <View class="w-[236px] gap-px border-r border-border bg-sidebar px-2.5 py-3 max-[640px]:hidden">
      <SidebarItem label="Today" icon="today" target="today" count={thingsNeedingYou()} />
      <SidebarItem label="Inbox" icon="inbox" target="inbox" count={inbox().unreadMessageCount} />
    </View>
  );
}

function App() {
  return (
    <View class="flex-1 flex-row bg-background">
      <Sidebar />
      <View class="flex-1">
        <If when={page() === "today"} else={<InboxPage />}>
          <TodayPage />
        </If>
        <If when={message()}>{(shown) => <MessagePage message={shown()} />}</If>
        <ConfirmationToast />
      </View>
    </View>
  );
}

mount(() => (
  <Window id="main" title="Scritto" defaultSize={{ width: 1100, height: 760 }} minSize={{ width: 480, height: 480 }}>
    <App />
  </Window>
));
