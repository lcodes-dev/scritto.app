// Inbox and Later: new senders first, then the mail in cards by day, then the bundles.
// A row opens its email on top of the list.
import { List, Text, View } from "nsh";
import { Button as BaseButton } from "nsh/base";
import type { InboxRow } from "../core-types/InboxRow";
import { FilterChips } from "../FilterChips";
import {
  archivedAccountId,
  exportAccountAsMbox,
  filters,
  goToPage,
  inbox,
  loadMoreInboxRows,
  page,
  showAllMail,
  showBundle,
  showConversation,
  sidebar,
} from "../store";
import { Avatar } from "../ui/Avatar";
import { BundleRow } from "../ui/BundleRow";
import { Button } from "../ui/Button";
import { Icon } from "../ui/Icon";
import { Card, COLUMN_WIDTH, PageHeader, SectionLabel } from "../ui/Layout";

const COLUMN_STYLE = { maxWidth: COLUMN_WIDTH + 48 };

export function InboxPage() {
  const rows = () => inbox().rows;
  const startsSection = (row: InboxRow, index: number) => rows()[index - 1]?.daySectionLabel !== row.daySectionLabel;
  const endsSection = (row: InboxRow, index: number) => rows()[index + 1]?.daySectionLabel !== row.daySectionLabel;
  const title = () => {
    if (page() === "archivedAccount") {
      const account = sidebar().accounts.find((shown) => shown.accountId === archivedAccountId());
      return account && !account.isArchived ? `All mail · ${account.emailAddress}` : inbox().title;
    }
    const account = sidebar().accounts.find((shown) => shown.accountId === filters().accountId);
    return page() === "inbox" && account && !filters().bundle ? account.emailAddress : inbox().title;
  };
  const archivedAccount = () =>
    page() === "archivedAccount"
      ? sidebar().accounts.find((shown) => shown.accountId === archivedAccountId() && shown.isArchived)?.accountId
      : undefined;
  /** The end of the inbox is reached: archived mail is in All mail. */
  const showsAllMailLink = () =>
    page() === "inbox" &&
    !filters().bundle &&
    filters().searchText === "" &&
    !filters().year &&
    !filters().people?.length &&
    inbox().firstRowNumber + rows().length >= inbox().conversationCount;
  return (
    <View class="flex-1">
      <PageHeader title={title()}>
        <If when={page() === "inbox" && filters().bundle}>
          <Button label="Back to the inbox" icon="back" look="quiet" onPress={() => showBundle(null)} />
        </If>
        <If when={page() === "inbox"}>
          <FilterChips />
        </If>
      </PageHeader>
      <List
        each={rows()}
        keyExtractor={(row) => row.conversationId}
        estimatedItemSize={50}
        onLoadMore={loadMoreInboxRows}
        class="flex-1"
        contentClass="pb-10 pt-2"
        header={
          <View class="w-full self-center px-6" style={COLUMN_STYLE}>
            <If when={archivedAccount()}>
              {(accountId) => <ArchiveNote accountId={accountId()} />}
            </If>
            <If when={inbox().newSenders.length > 0}>
              <NewSendersLine />
            </If>
          </View>
        }
        footer={
          <View class="w-full self-center px-6" style={COLUMN_STYLE}>
            <If when={showsAllMailLink()}>
              <View class="flex-row items-center justify-center gap-3 pt-6">
                <Text class="text-[13px] text-muted-foreground">That's all of your inbox. What you archived is in All mail.</Text>
                <Button label="All mail" icon="archive" onPress={() => showAllMail(filters().accountId ?? null)} />
              </View>
            </If>
            <If when={inbox().bundles.length > 0}>
              <View class="h-4" />
              <Card>
                <Each of={inbox().bundles} key={(card) => card.bundle}>
                  {(card) => <BundleRow card={card()} />}
                </Each>
              </Card>
            </If>
          </View>
        }
        empty={
          <Text class="p-8 text-center text-muted-foreground">
            {page() === "later" ? "Nothing put off for later." : "Nothing matches. Remove a filter to widen the search."}
          </Text>
        }
      >
        {(row, index) => (
          <View class="w-full self-center px-6" style={COLUMN_STYLE}>
            <If when={startsSection(row(), index())}>
              <SectionLabel text={row().daySectionLabel} />
            </If>
            <InboxRowButton
              row={row()}
              isFirst={startsSection(row(), index())}
              isLast={endsSection(row(), index())}
            />
          </View>
        )}
      </List>
    </View>
  );
}

/** Who wrote for the first time, in one line; Review lets them in or blocks them. */
function NewSendersLine() {
  const senders = () => inbox().newSenders;
  const names = () => {
    const shown = senders().slice(0, 2).map((sender) => sender.senderName);
    const more = senders().length - shown.length;
    return more > 0 ? `${shown.join(", ")} and ${more} more` : shown.join(" and ");
  };
  return (
    <BaseButton
      onPress={() => goToPage("newSenders")}
      accessibilityLabel={`${senders().length} new senders: ${names()}. Review`}
      class="mt-4 flex-row items-center gap-3 rounded-(--radius-card) border border-border bg-card px-4 py-3 shadow-sm hover:bg-hover"
    >
      <View class="h-7 w-7 items-center justify-center rounded-full border border-border">
        <Icon name="people" size={14} color="muted-foreground" />
      </View>
      <Text class="line-clamp-1 flex-1 text-[13px] text-muted-foreground">
        <Text class="font-semibold text-foreground">{`${senders().length} new ${senders().length === 1 ? "sender" : "senders"}`}</Text>
        {` · ${names()} waiting to be let in`}
      </Text>
      <Text class="text-[13px] font-medium text-primary">Review</Text>
      <Icon name="next" size={14} color="primary" />
    </BaseButton>
  );
}

/** What an archived account is, above its mail. */
function ArchiveNote(props: { accountId: string }) {
  return (
    <View class="mt-4 flex-row gap-3 rounded-(--radius-card) border border-border bg-card px-3.5 py-3 shadow-sm">
      <View class="h-8 w-8 items-center justify-center rounded-[9px] bg-selected">
        <Icon name="archive" size={17} />
      </View>
      <View class="flex-1 gap-1">
        <Text class="text-[13.5px] font-semibold text-foreground">Saved archive · read-only</Text>
        <Text class="text-[12.5px] text-muted-foreground">
          Scritto no longer syncs this account. All its mail and attachments stay on this computer, so you can still
          read, search and forward them. Nothing syncs and nothing can be sent from it.
        </Text>
        <View class="flex-row pt-1.5">
          <Button
            label="Export as mbox"
            hint="Saves all its mail in one file in Downloads"
            onPress={() => exportAccountAsMbox(props.accountId)}
          />
        </View>
      </View>
    </View>
  );
}

/** A row of a day's card: the first and last rows round the card's corners.
 * Unread mail has a dot and dark bold text; read mail is quieter. */
function InboxRowButton(props: { row: InboxRow; isFirst: boolean; isLast: boolean }) {
  const unread = () => props.row.isUnread;
  // One account shown (or only one added): its colour says nothing.
  const showsAccountColour = () => !filters().accountId && sidebar().accounts.length > 1;
  const cardEdges = () =>
    [
      props.isFirst ? "rounded-t-[14px] border-t" : "border-t",
      props.isLast ? "rounded-b-[14px] border-b" : "",
    ].join(" ");
  return (
    <BaseButton
      onPress={() => showConversation(props.row.conversationId)}
      accessibilityLabel={`${unread() ? "Unread. " : ""}${props.row.senderNames}, ${props.row.subject}, ${props.row.timeLabel}`}
      class={`flex-row items-center gap-2.5 border-x border-border bg-card py-[7px] pl-2 pr-4 hover:bg-hover focus-visible:bg-selected ${cardEdges()}`}
    >
      <View class="w-2 items-center">
        <If when={unread()}>
          <View class="h-2 w-2 rounded-full bg-primary" />
        </If>
      </View>
      <Avatar name={props.row.senderNames} logo={props.row.senderLogo} />
      <View class="flex-1 gap-px">
        <View class="flex-row items-center gap-1.5">
          <Text
            class={`line-clamp-1 flex-1 text-[13.5px] ${unread() ? "font-bold text-foreground" : "font-normal text-muted-foreground"}`}
          >
            {props.row.senderNames}
            <Text class="font-normal text-faint">{props.row.messageCount > 1 ? `  ${props.row.messageCount}` : ""}</Text>
          </Text>
          <If when={props.row.hasAttachments}>
            <Icon name="attachment" size={13} color="faint" />
          </If>
          <Text class={`text-xs ${unread() ? "font-semibold text-primary" : "text-faint"}`}>{props.row.timeLabel}</Text>
          <If when={showsAccountColour()}>
            <View class="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: props.row.accountColor }} />
          </If>
        </View>
        <Text class="line-clamp-1 text-[12.5px] text-faint">
          <Text class={unread() ? "font-semibold text-foreground" : "text-muted-foreground"}>{props.row.subject}</Text>
          {` · ${props.row.preview}`}
        </Text>
      </View>
    </BaseButton>
  );
}
