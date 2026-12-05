// The window: a sidebar with the pages and accounts, the page itself, and an
// open conversation on top; ⌘K opens the command palette. Before a licence
// code is typed in it asks for one, and without any account it shows the
// welcome page.
import { effect, keymap, mount, Text, View } from "nsh";
import { Button as BaseButton } from "nsh/base";
import { Application, Window } from "nsh/desktop";
import { promptForUpdate } from "nsh/updater";
import { AccountRow } from "./src/AccountRow";
import { CommandPalette } from "./src/CommandPalette";
import { openComposer, undoLastAction, writeEmail, writeEmailFromLink } from "./src/Composer";
import { ConfirmationToast } from "./src/ConfirmationToast";
import { AddAccountPage } from "./src/pages/AddAccountPage";
import { CalendarPage } from "./src/pages/CalendarPage";
import { ConversationPage } from "./src/pages/ConversationPage";
import { InboxPage } from "./src/pages/InboxPage";
import { LicencePage } from "./src/pages/LicencePage";
import { RulesPage } from "./src/pages/RulesPage";
import { SettingsPage } from "./src/pages/SettingsPage";
import { SenderAddressesPage } from "./src/pages/SenderAddressesPage";
import { TodayPage } from "./src/pages/TodayPage";
import { TodoPage } from "./src/pages/TodoPage";
import {
  closeConversation,
  conversation,
  draftsToShow,
  goToPage,
  hasAccounts,
  keepScreensUpToDate,
  launchArguments,
  licence,
  openCommandPalette,
  page,
  performAndClose,
  sidebar,
  type Page,
} from "./src/store";
import { Icon, type IconName } from "./src/ui/Icon";

keymap.bind("mod+1", () => goToPage("today"));
keymap.bind("mod+2", () => goToPage("inbox"));
keymap.bind("mod+3", () => goToPage("later"));
keymap.bind("mod+4", () => goToPage("todo"));
keymap.bind("mod+5", () => goToPage("calendar"));
keymap.bind("mod+k", openCommandPalette);
keymap.bind("escape", closeConversation);
keymap.bind("mod+z", undoLastAction);
keymap.bind("mod+n", () => writeEmail({ type: "new" }));
keymap.bind("e", () => {
  const shown = conversation();
  if (shown?.isInInbox) performAndClose({ type: "archiveConversation", conversationId: shown.conversationId });
});
keymap.bind("u", () => {
  const shown = conversation();
  if (shown) performAndClose({ type: "markConversationAsUnread", conversationId: shown.conversationId });
});
keymap.bind("r", () => {
  const shown = conversation();
  if (shown) writeEmail({ type: "reply", messageId: shown.shownMessage.messageId, toEveryone: false });
});
keymap.bind("a", () => {
  const shown = conversation();
  if (shown) writeEmail({ type: "reply", messageId: shown.shownMessage.messageId, toEveryone: true });
});
keymap.bind("f", () => {
  const shown = conversation();
  if (shown) writeEmail({ type: "forward", messageId: shown.shownMessage.messageId });
});

// As the system's mail app, Linux starts Scritto with a mailto: link; a later
// launch hands its link to the Scritto already running.
launchArguments().forEach(writeEmailFromLink);
Application.on("secondInstance", ({ args }) => args.forEach(writeEmailFromLink));

// An email an AI app wrote opens for the person to check and send.
effect(() => draftsToShow().forEach(openComposer));

keepScreensUpToDate();
// Asks only when there is a new version, as Mac apps do; development runs never update.
promptForUpdate({ quiet: true });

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
  return (
    <View class="w-[236px] gap-px border-r border-border bg-sidebar px-2.5 py-3 max-[640px]:hidden">
      <BaseButton
        onPress={() => writeEmail({ type: "new" })}
        accessibilityLabel="Write an email"
        accessibilityHint="Ctrl or ⌘ N"
        class="mb-2 h-8 flex-row items-center gap-2.5 rounded-(--radius) border border-border bg-card px-2.5 hover:bg-hover"
      >
        <Icon name="write" color="foreground" />
        <Text class="text-[13.5px] font-medium text-foreground">Write</Text>
      </BaseButton>
      <SidebarItem label="Today" icon="today" target="today" count={sidebar().thingsNeedingYou} />
      <SidebarItem label="Inbox" icon="inbox" target="inbox" count={sidebar().unreadConversationsInInbox} />
      <SidebarItem label="Later" icon="later" target="later" count={sidebar().conversationsInLater} />
      <SidebarItem label="To-do" icon="todo" target="todo" count={sidebar().openTodos} />
      <SidebarItem label="Calendar" icon="calendar" target="calendar" count={0} />
      <View class="flex-1" />
      <Text role="header" class="px-2.5 pb-1 text-xs font-semibold text-faint">
        Accounts
      </Text>
      <Each of={sidebar().accounts} key={(account) => account.accountId}>
        {(account) => <AccountRow account={account()} />}
      </Each>
      <SidebarItem label="Add account" icon="add" target="addAccount" count={0} />
      <SidebarItem label="Signatures" icon="mail" target="senderAddresses" count={0} />
      <SidebarItem label="Rules" icon="rules" target="rules" count={0} />
      <SidebarItem label="Settings" icon="settings" target="settings" count={0} />
    </View>
  );
}

function CurrentPage() {
  return (
    <>
      <If when={page() === "today"}>
        <TodayPage />
      </If>
      <If when={page() === "inbox" || page() === "later" || page() === "archivedAccount"}>
        <InboxPage />
      </If>
      <If when={page() === "todo"}>
        <TodoPage />
      </If>
      <If when={page() === "calendar"}>
        <CalendarPage />
      </If>
      <If when={page() === "addAccount"}>
        <AddAccountPage isWelcome={false} />
      </If>
      <If when={page() === "rules"}>
        <RulesPage />
      </If>
      <If when={page() === "senderAddresses"}>
        <SenderAddressesPage />
      </If>
      <If when={page() === "settings"}>
        <SettingsPage />
      </If>
    </>
  );
}

function App() {
  return (
    <If
      when={licence().isLicensed}
      else={
        <View class="flex-1 bg-background">
          <LicencePage />
        </View>
      }
    >
      <MailApp />
    </If>
  );
}

function MailApp() {
  return (
    <If when={hasAccounts()} else={<View class="flex-1 bg-background"><AddAccountPage isWelcome /></View>}>
      <View class="flex-1 flex-row bg-background">
        <Sidebar />
        <View class="flex-1">
          <CurrentPage />
          <If when={conversation()}>{(shown) => <ConversationPage conversation={shown()} />}</If>
          <ConfirmationToast />
          <CommandPalette />
        </View>
      </View>
    </If>
  );
}

mount(() => (
  <Window id="main" title="Scritto" defaultSize={{ width: 1100, height: 760 }} minSize={{ width: 480, height: 480 }}>
    <App />
  </Window>
));
