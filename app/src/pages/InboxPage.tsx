// Inbox and Later: the list only. A row opens its email on top of the list.
import { List, Text, View } from "nsh";
import { Button as BaseButton, Input } from "nsh/base";
import type { InboxRow } from "../core-types/InboxRow";
import { FilterChips } from "../FilterChips";
import {
  archivedAccountId,
  changeFilters,
  exportAccountAsMbox,
  filters,
  inbox,
  loadMoreInboxRows,
  page,
  showBundle,
  showConversation,
} from "../store";
import { BundleRow } from "../ui/BundleRow";
import { Button } from "../ui/Button";
import { Avatar } from "../ui/Avatar";
import { Icon } from "../ui/Icon";
import { Card, COLUMN_WIDTH, PageHeader } from "../ui/Layout";

export function InboxPage() {
  const startsNewSection = (row: InboxRow, index: number) =>
    index === 0 || inbox().rows[index - 1]?.daySectionLabel !== row.daySectionLabel;
  return (
    <View class="flex-1">
      <PageHeader title={inbox().title}>
        <If when={page() === "archivedAccount" ? archivedAccountId() : null}>
          {(accountId) => (
            <Button label="Export as mbox" hint="Saves all its mail in one file in Downloads" onPress={() => exportAccountAsMbox(accountId())} />
          )}
        </If>
        <If when={page() === "inbox" && filters().bundle}>
          <Button label="Back to the inbox" icon="back" look="quiet" onPress={() => showBundle(null)} />
        </If>
        <If when={page() === "inbox"}>
          <View class="h-[30px] w-72 flex-row items-center gap-1.5 rounded-(--radius) border border-border bg-card px-2">
            <Icon name="search" size={15} color="faint" />
            <Input
              value={filters().searchText ?? ""}
              onChange={({ value }) => changeFilters({ searchText: value })}
              placeholder="Search"
              accessibilityLabel="Search all mail"
              class="h-7 flex-1 text-[13.5px] text-foreground placeholder:text-faint"
            />
          </View>
        </If>
      </PageHeader>
      <If when={page() === "inbox"}>
        <FilterChips />
      </If>
      <List
        each={inbox().rows}
        keyExtractor={(row) => row.conversationId}
        estimatedItemSize={52}
        onLoadMore={loadMoreInboxRows}
        class="flex-1"
        contentClass="pb-10"
        header={
          <If when={inbox().bundles.length > 0}>
            <View class="w-full self-center px-6 pt-4" style={{ maxWidth: COLUMN_WIDTH + 48 }}>
              <Card>
                <Each of={inbox().bundles} key={(card) => card.bundle}>
                  {(card) => <BundleRow card={card()} />}
                </Each>
              </Card>
            </View>
          </If>
        }
        empty={
          <Text class="p-8 text-center text-muted-foreground">
            {page() === "later" ? "Nothing put off for later." : "Nothing matches."}
          </Text>
        }
      >
        {(row, index) => (
          <View class="w-full self-center px-6" style={{ maxWidth: COLUMN_WIDTH + 48 }}>
            <If when={startsNewSection(row(), index())}>
              <Text role="header" class="px-1 pb-2 pt-5 text-xs font-semibold text-faint">
                {row().daySectionLabel}
              </Text>
            </If>
            <InboxRowButton row={row()} />
          </View>
        )}
      </List>
    </View>
  );
}

function InboxRowButton(props: { row: InboxRow }) {
  const weight = () => (props.row.isUnread ? "font-semibold" : "font-normal");
  return (
    <BaseButton
      onPress={() => showConversation(props.row.conversationId)}
      accessibilityLabel={`${props.row.isUnread ? "Unread. " : ""}${props.row.senderNames}, ${props.row.subject}, ${props.row.timeLabel}`}
      class="flex-row items-center gap-2.5 border-b border-border bg-card px-4 py-[7px] hover:bg-hover focus-visible:bg-selected"
    >
      <View class={`h-1.5 w-1.5 rounded-full ${props.row.isUnread ? "bg-primary" : ""}`} />
      <Avatar name={props.row.senderNames} />
      <View class="flex-1 gap-px">
        <View class="flex-row items-center gap-1.5">
          <Text class={`line-clamp-1 flex-1 text-[13.5px] text-foreground ${weight()}`}>
            {props.row.senderNames}
            <Text class="font-normal text-faint">{props.row.messageCount > 1 ? `  ${props.row.messageCount}` : ""}</Text>
          </Text>
          <If when={props.row.hasAttachments}>
            <Icon name="attachment" size={13} color="faint" />
          </If>
          <Text class="text-xs text-faint">{props.row.timeLabel}</Text>
          <View class="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: props.row.accountColor }} />
        </View>
        <Text class="line-clamp-1 text-[12.5px] text-muted-foreground">
          <Text class={`text-foreground ${weight()}`}>{props.row.subject}</Text>
          {` · ${props.row.preview}`}
        </Text>
      </View>
    </BaseButton>
  );
}
