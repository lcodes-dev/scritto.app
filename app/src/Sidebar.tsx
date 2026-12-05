// The sidebar: search and Write, the pages, the accounts with their unread
// mail, Settings, and how syncing goes.
import { platform, Text, View } from "nsh";
import { Button as BaseButton } from "nsh/base";
import type { SidebarAccount } from "./core-types/SidebarAccount";
import {
  archivedAccountId,
  filters,
  goToPage,
  openCommandPalette,
  page,
  showArchivedAccount,
  showInboxOf,
  sidebar,
  type Page,
} from "./store";
import { Icon, type IconName } from "./ui/Icon";
import { WriteButton } from "./ui/Layout";

function SidebarItem(props: { label: string; icon: IconName; isSelected: boolean; count: number; onPress: () => void }) {
  return (
    <BaseButton
      onPress={props.onPress}
      selected={props.isSelected}
      accessibilityLabel={props.count ? `${props.label}, ${props.count}` : props.label}
      class="h-8 flex-row items-center gap-2.5 rounded-(--radius) px-2.5 hover:bg-sidebar-hover focus-visible:bg-sidebar-hover selected:bg-sidebar-selected"
    >
      <Icon name={props.icon} color={props.isSelected ? "sidebar-selected-foreground" : "sidebar-muted"} />
      <Text class={`flex-1 text-[13.5px] ${props.isSelected ? "font-semibold text-sidebar-selected-foreground" : "text-sidebar-foreground"}`}>
        {props.label}
      </Text>
      <If when={props.count > 0}>
        <Text class="text-xs text-sidebar-faint">{String(props.count)}</Text>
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
      class="h-8 flex-row items-center gap-2.5 rounded-(--radius) px-2.5 hover:bg-sidebar-hover selected:bg-sidebar-selected"
    >
      <View class="mx-1 h-2 w-2 rounded-full" style={{ backgroundColor: account().color }} />
      <Text class={`line-clamp-1 flex-1 text-[13.5px] ${isSelected() ? "font-semibold text-sidebar-selected-foreground" : "text-sidebar-foreground"}`}>
        {account().emailAddress}
      </Text>
      <If
        when={account().isArchived}
        else={
          <If when={account().unreadConversationsInInbox > 0}>
            <Text class="text-xs text-sidebar-faint">{String(account().unreadConversationsInInbox)}</Text>
          </If>
        }
      >
        <Text class="rounded-[5px] bg-sidebar-selected px-1.5 py-px text-[10.5px] font-semibold text-sidebar-muted">Archive</Text>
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
          <Text class="text-xs text-sidebar-muted">Synced · works offline</Text>
        </View>
      }
    >
      {(account) => (
        <BaseButton
          onPress={() => goToPage("settings")}
          accessibilityLabel={`${account().emailAddress}: ${account().syncStatus}`}
          class="flex-row items-center gap-2 rounded-(--radius) p-2.5 hover:bg-sidebar-hover"
        >
          <View class="h-2 w-2 rounded-full bg-destructive" />
          <Text class="line-clamp-2 flex-1 text-xs text-destructive">{`${account().emailAddress}: ${account().syncStatus}`}</Text>
        </BaseButton>
      )}
    </If>
  );
}

export function Sidebar() {
  const inboxOfEveryAccount = () => page() === "inbox" && !filters().accountId;
  return (
    <View class="w-[236px] gap-px border-r border-sidebar-border bg-sidebar px-2.5 py-3 max-[640px]:hidden">
      <View class="mb-2.5 flex-row gap-1.5">
        <BaseButton
          onPress={openCommandPalette}
          accessibilityLabel="Search and commands"
          accessibilityHint="Ctrl or ⌘ K"
          class="h-[34px] flex-1 flex-row items-center gap-2 rounded-[9px] border border-sidebar-border bg-sidebar-control px-2.5 hover:bg-sidebar-hover"
        >
          <Icon name="search" color="sidebar-muted" />
          <Text class="flex-1 text-[13.5px] text-sidebar-muted">Search</Text>
          <Text class="rounded-[5px] border border-sidebar-border px-1.5 text-[11px] font-medium text-sidebar-muted">
            {platform.os === "macos" ? "⌘K" : "Ctrl K"}
          </Text>
        </BaseButton>
        <WriteButton size={34} isOnSidebar />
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
      <PageItem label="Notes" icon="note" target="notes" count={0} />
      <Text role="header" class="px-2.5 pb-1 pt-4 text-xs font-semibold text-sidebar-faint">
        Accounts
      </Text>
      <Each of={sidebar().accounts} key={(account) => account.accountId}>
        {(account) => <AccountItem account={account()} />}
      </Each>
      <PageItem label="Add account" icon="add" target="addAccount" count={0} />
      <View class="flex-1" />
      <View class="-mx-2.5 mb-2 border-t border-sidebar-border" />
      <PageItem label="Connections" icon="plug" target="connections" count={0} />
      <PageItem label="Settings" icon="settings" target="settings" count={0} />
      <SyncStatus />
    </View>
  );
}
