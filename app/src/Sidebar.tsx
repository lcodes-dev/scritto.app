// The sidebar: search and the one compose button, the pages, the accounts with their unread
// mail, the trial's days left, Settings, and how syncing goes.
import { platform, Text, View } from "nsh";
import { Button as BaseButton } from "nsh/base";
import { Menu } from "nsh/desktop";
import type { SidebarAccount } from "./core-types/SidebarAccount";
import {
  archivedAccountId,
  checkForNewMail,
  filters,
  goToPage,
  licence,
  openCommandPalette,
  page,
  pauseSyncing,
  showArchivedAccount,
  showInboxOf,
  sidebar,
  type Page,
} from "./store";
import { writeEmail } from "./Composer";
import { daysLeftText } from "./pages/LicencePage";
import { Icon, type IconName } from "./ui/Icon";
import { CARD_SHADOW, CONTROL_SHADOW, headingFont } from "./ui/Layout";

function SidebarItem(props: {
  label: string;
  icon: IconName;
  isSelected: boolean;
  count: number;
  countIsStrong?: boolean;
  onPress: () => void;
}) {
  return (
    <BaseButton
      onPress={props.onPress}
      selected={props.isSelected}
      accessibilityLabel={props.count ? `${props.label}, ${props.count}` : props.label}
      class={`h-[33px] flex-row items-center gap-2.5 rounded-[9px] border border-transparent px-2.5 hover:bg-sidebar-hover focus-visible:bg-sidebar-hover selected:border-sidebar-border selected:bg-sidebar-selected ${props.isSelected ? CARD_SHADOW : ""}`}
    >
      <Icon name={props.icon} color={props.isSelected ? "primary" : "sidebar-muted"} />
      <Text class={`flex-1 text-[13.5px] ${props.isSelected ? "font-semibold text-sidebar-selected-foreground" : "text-sidebar-foreground"}`}>
        {props.label}
      </Text>
      <If when={props.count > 0}>
        <Text
          class={`min-w-[22px] text-right text-xs ${props.countIsStrong ? "font-semibold text-sidebar-foreground" : "text-sidebar-faint"}`}
        >
          {String(props.count)}
        </Text>
      </If>
    </BaseButton>
  );
}

function PageItem(props: { label: string; icon: IconName; target: Page; count?: number; countIsStrong?: boolean }) {
  return (
    <SidebarItem
      label={props.label}
      icon={props.icon}
      count={props.count ?? 0}
      countIsStrong={props.countIsStrong}
      isSelected={page() === props.target}
      onPress={() => goToPage(props.target)}
    />
  );
}

/** An account: its inbox on a press; syncing now, paused, or archived at a
 * glance; a right click pauses or resumes its syncing. */
function AccountItem(props: { account: SidebarAccount }) {
  const account = () => props.account;
  const isSelected = () =>
    account().isArchived
      ? page() === "archivedAccount" && archivedAccountId() === account().accountId
      : page() === "inbox" && filters().accountId === account().accountId;
  const open = () => (account().isArchived ? showArchivedAccount(account().accountId) : showInboxOf(account().accountId));
  const canPause = () => !account().isArchived && account().signIn !== "";
  return (
    <BaseButton
      onPress={open}
      onContextMenu={(event) => {
        if (!canPause()) return;
        Menu.popup(
          [
            {
              label: "Check for new mail",
              onSelect: checkForNewMail,
            },
            {
              label: account().isPaused ? "Resume syncing" : "Pause syncing",
              onSelect: () => pauseSyncing(account().accountId, !account().isPaused),
            },
          ],
          event.pagePosition,
        );
      }}
      selected={isSelected()}
      accessibilityLabel={`${account().emailAddress}, ${account().syncStatus}`}
      tooltip={account().syncStatus}
      class={`h-[33px] flex-row items-center gap-2.5 rounded-[9px] px-2.5 hover:bg-sidebar-hover selected:bg-sidebar-selected ${isSelected() ? CARD_SHADOW : ""}`}
    >
      <View class="mx-1 h-2 w-2 rounded-full" style={{ backgroundColor: account().color, opacity: account().isPaused ? 0.35 : 1 }} />
      <Text class={`line-clamp-1 flex-1 text-[13.5px] ${isSelected() ? "font-semibold text-sidebar-selected-foreground" : "text-sidebar-foreground"}`}>
        {account().emailAddress}
      </Text>
      <If when={account().isSyncing}>
        <View accessibilityLabel="Syncing now" class="flex-row">
          <Icon name="sync" size={13} color="faint" />
        </View>
      </If>
      <If
        when={account().isArchived}
        else={
          <If
            when={account().isPaused}
            else={
              <If when={account().unreadConversationsInInbox > 0}>
                <Text class="min-w-[22px] text-right text-xs text-sidebar-faint">{String(account().unreadConversationsInInbox)}</Text>
              </If>
            }
          >
            <Text class="rounded-[5px] bg-sidebar-selected px-1.5 py-px text-[10.5px] font-semibold text-sidebar-muted">Paused</Text>
          </If>
        }
      >
        <Text class="rounded-[5px] bg-sidebar-selected px-1.5 py-px text-[10.5px] font-semibold text-sidebar-muted">Archive</Text>
      </If>
    </BaseButton>
  );
}

/** Asks the servers for new mail now, beside New message. Spins while an account syncs. */
function CheckMailButton() {
  const isSyncing = () => sidebar().accounts.some((account) => account.isSyncing);
  return (
    <BaseButton
      onPress={checkForNewMail}
      accessibilityLabel="Check for new mail"
      accessibilityHint="Shift-Command-N"
      tooltip={isSyncing() ? "Checking for new mail…" : "Check for new mail (⇧⌘N)"}
      class={`h-[34px] w-[34px] items-center justify-center rounded-[9px] border border-sidebar-border bg-sidebar-control hover:bg-sidebar-hover ${CONTROL_SHADOW}`}
    >
      <Icon name="sync" color={isSyncing() ? "sidebar-muted" : "sidebar-foreground"} />
    </BaseButton>
  );
}

/** The one button that starts a new email, beside Search. */
function ComposeButton() {
  return (
    <BaseButton
      onPress={() => writeEmail({ type: "new" })}
      accessibilityLabel="New message"
      accessibilityHint="C"
      tooltip="New message (C)"
      class={`h-[34px] w-[34px] items-center justify-center rounded-[9px] border border-sidebar-border bg-sidebar-control hover:bg-sidebar-hover ${CONTROL_SHADOW}`}
    >
      <Icon name="write" color="sidebar-foreground" />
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

/** During the trial, the days left; it opens the page to type a licence key. */
function TrialStatus() {
  return (
    <If when={licence().trialDaysLeft}>
      {(daysLeft) => (
        <SidebarItem
          label={`${daysLeftText(daysLeft())} in your trial`}
          icon="key"
          count={0}
          isSelected={page() === "licence"}
          onPress={() => goToPage("licence")}
        />
      )}
    </If>
  );
}

export function Sidebar() {
  const inboxOfEveryAccount = () => page() === "inbox" && !filters().accountId;
  return (
    <View class="w-[236px] gap-px border-r border-sidebar-border bg-sidebar px-2.5 pb-3 max-[640px]:hidden">
      <Text accessibilityElementsHidden class="px-2 pb-3 text-[19px] font-semibold text-sidebar-foreground" style={headingFont()}>
        Scritto
      </Text>
      <View class="mb-2.5 flex-row gap-1.5">
        <BaseButton
          onPress={openCommandPalette}
          accessibilityLabel="Search and commands"
          accessibilityHint="Ctrl or ⌘ K"
          class={`h-[34px] flex-1 flex-row items-center gap-2 rounded-[9px] border border-sidebar-border bg-sidebar-control px-2.5 hover:bg-sidebar-hover ${CONTROL_SHADOW}`}
        >
          <Icon name="search" color="sidebar-muted" />
          <Text class="flex-1 text-[13.5px] text-sidebar-muted">Search</Text>
          <Text class="rounded-[5px] border border-sidebar-border bg-sidebar px-1.5 font-mono text-[11px] font-medium text-sidebar-muted">
            {platform.os === "macos" ? "⌘K" : "Ctrl K"}
          </Text>
        </BaseButton>
        <CheckMailButton />
        <ComposeButton />
      </View>
      <PageItem label="Today" icon="today" target="today" count={sidebar().thingsNeedingYou} countIsStrong />
      <SidebarItem
        label="Inbox"
        icon="inbox"
        count={sidebar().unreadConversationsInInbox}
        isSelected={inboxOfEveryAccount()}
        onPress={() => showInboxOf(null)}
      />
      <PageItem label="To-do" icon="todo" target="todo" />
      <PageItem label="Calendar" icon="calendar" target="calendar" />
      <PageItem label="Notes" icon="note" target="notes" />
      <Text role="header" class="px-2.5 pb-1 pt-4 text-xs font-medium text-sidebar-faint">
        Accounts
      </Text>
      <Each of={sidebar().accounts} key={(account) => account.accountId}>
        {(account) => <AccountItem account={account()} />}
      </Each>
      <PageItem label="Add account" icon="add" target="addAccount" />
      <View class="flex-1" />
      <View class="-mx-2.5 mb-2 border-t border-sidebar-border" />
      <TrialStatus />
      <PageItem label="Connections" icon="plug" target="connections" />
      <PageItem label="Settings" icon="settings" target="settings" />
      <SyncStatus />
    </View>
  );
}
