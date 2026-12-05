// The window: a sidebar with the pages and accounts, the page itself, and an
// open conversation on top; ⌘K opens the command palette. Before a licence
// code is typed in it asks for one, and without any account it shows the
// welcome page.
import { effect, keymap, mount, platform, Text, View } from "nsh";
import { Button as BaseButton } from "nsh/base";
import { Application, Window } from "nsh/desktop";
import { promptForUpdate } from "nsh/updater";
import type { SidebarAccount } from "./src/core-types/SidebarAccount";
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
  archivedAccountId,
  filters,
  goToPage,
  hasAccounts,
  keepScreensUpToDate,
  launchArguments,
  licence,
  openCommandPalette,
  page,
  performAndClose,
  showArchivedAccount,
  showInboxOf,
  sidebar,
  type Page,
} from "./src/store";
import { Icon, type IconName } from "./src/ui/Icon";
import { WriteButton } from "./src/ui/Layout";

keymap.bind("mod+1", () => goToPage("today"));
keymap.bind("mod+2", () => showInboxOf(null));
keymap.bind("mod+3", () => goToPage("todo"));
keymap.bind("mod+4", () => goToPage("calendar"));
keymap.bind("mod+5", () => goToPage("later"));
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

function SidebarItem(props: { label: string; icon: IconName; isSelected: boolean; count: number; onPress: () => void }) {
  return (
    <BaseButton
      onPress={props.onPress}
      selected={props.isSelected}
      accessibilityLabel={props.count ? `${props.label}, ${props.count}` : props.label}
      class="h-8 flex-row items-center gap-2.5 rounded-(--radius) px-2.5 hover:bg-hover focus-visible:bg-hover selected:bg-selected"
    >
      <Icon name={props.icon} color={props.isSelected ? "foreground" : "muted-foreground"} />
      <Text class={`flex-1 text-[13.5px] ${props.isSelected ? "font-semibold text-foreground" : "text-sidebar-foreground"}`}>
        {props.label}
      </Text>
      <If when={props.count > 0}>
        <Text class="text-xs text-faint">{String(props.count)}</Text>
      </If>
    </BaseButton>
  );
}

function PageItem(props: { label: string; icon: IconName; target: Page; count: number }) {
  return (
    <SidebarItem
      label={props.label}
      icon={props.icon}
      count={props.count}
      isSelected={page() === props.target}
      onPress={() => goToPage(props.target)}
    />
  );
}

function AccountItem(props: { account: SidebarAccount }) {
  const account = () => props.account;
  const isSelected = () =>
    account().isArchived
      ? page() === "archivedAccount" && archivedAccountId() === account().accountId
      : page() === "inbox" && filters().accountId === account().accountId;
  const open = () => (account().isArchived ? showArchivedAccount(account().accountId) : showInboxOf(account().accountId));
  return (
    <BaseButton
      onPress={open}
      selected={isSelected()}
      accessibilityLabel={`${account().emailAddress}, ${account().syncStatus}`}
      tooltip={account().syncStatus}
      class="h-8 flex-row items-center gap-2.5 rounded-(--radius) px-2.5 hover:bg-hover selected:bg-selected"
    >
      <View class="mx-1 h-2 w-2 rounded-full" style={{ backgroundColor: account().color }} />
      <Text class={`line-clamp-1 flex-1 text-[13.5px] ${isSelected() ? "font-semibold text-foreground" : "text-sidebar-foreground"}`}>
        {account().emailAddress}
      </Text>
      <If
        when={account().isArchived}
        else={
          <If when={account().unreadConversationsInInbox > 0}>
            <Text class="text-xs text-faint">{String(account().unreadConversationsInInbox)}</Text>
          </If>
        }
      >
        <Text class="rounded-[5px] bg-selected px-1.5 py-px text-[10.5px] font-semibold text-muted-foreground">Archive</Text>
      </If>
    </BaseButton>
  );
}

/** How syncing goes, at the foot of the sidebar: a problem is named, and opens Settings. */
function SyncStatus() {
  const accountWithProblem = () => sidebar().accounts.find((account) => account.hasSyncProblem);
  return (
    <If
      when={accountWithProblem()}
      else={
        <View class="flex-row items-center gap-2 p-2.5">
          <View class="h-2 w-2 rounded-full bg-ok" />
          <Text class="text-xs text-muted-foreground">Synced · works offline</Text>
        </View>
      }
    >
      {(account) => (
        <BaseButton
          onPress={() => goToPage("settings")}
          accessibilityLabel={`${account().emailAddress}: ${account().syncStatus}`}
          class="flex-row items-center gap-2 rounded-(--radius) p-2.5 hover:bg-hover"
        >
          <View class="h-2 w-2 rounded-full bg-destructive" />
          <Text class="line-clamp-2 flex-1 text-xs text-destructive">{`${account().emailAddress}: ${account().syncStatus}`}</Text>
        </BaseButton>
      )}
    </If>
  );
}

function Sidebar() {
  const inboxOfEveryAccount = () => page() === "inbox" && !filters().accountId;
  return (
    <View class="w-[236px] gap-px border-r border-border bg-sidebar px-2.5 py-3 max-[640px]:hidden">
      <View class="mb-2.5 flex-row gap-1.5">
        <BaseButton
          onPress={openCommandPalette}
          accessibilityLabel="Search and commands"
          accessibilityHint="Ctrl or ⌘ K"
          class="h-[34px] flex-1 flex-row items-center gap-2 rounded-[9px] border border-border bg-card px-2.5 hover:bg-hover"
        >
          <Icon name="search" />
          <Text class="flex-1 text-[13.5px] text-muted-foreground">Search</Text>
          <Text class="rounded-[5px] border border-border bg-background px-1.5 text-[11px] font-medium text-muted-foreground">
            {platform.os === "macos" ? "⌘K" : "Ctrl K"}
          </Text>
        </BaseButton>
        <WriteButton size={34} />
      </View>
      <PageItem label="Today" icon="today" target="today" count={sidebar().thingsNeedingYou} />
      <SidebarItem
        label="Inbox"
        icon="inbox"
        count={sidebar().unreadConversationsInInbox}
        isSelected={inboxOfEveryAccount()}
        onPress={() => showInboxOf(null)}
      />
      <PageItem label="To-do" icon="todo" target="todo" count={sidebar().openTodos} />
      <PageItem label="Calendar" icon="calendar" target="calendar" count={0} />
      <Text role="header" class="px-2.5 pb-1 pt-4 text-xs font-semibold text-faint">
        Accounts
      </Text>
      <Each of={sidebar().accounts} key={(account) => account.accountId}>
        {(account) => <AccountItem account={account()} />}
      </Each>
      <PageItem label="Add account" icon="add" target="addAccount" count={0} />
      <View class="flex-1" />
      <View class="-mx-2.5 mb-2 border-t border-border" />
      <PageItem label="Settings" icon="settings" target="settings" count={0} />
      <SyncStatus />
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
