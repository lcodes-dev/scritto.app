// Today: one calm column with what needs the user, newest first.
import { Scroll, Text, View } from "nsh";
import { Button as BaseButton } from "nsh/base";
import type { NewSender } from "../core-types/NewSender";
import type { TodayRow } from "../core-types/TodayRow";
import { perform, showConversation, today } from "../store";
import { Avatar } from "../ui/Avatar";
import { Button } from "../ui/Button";
import { Card, PageColumn, PageHeader, SectionLabel } from "../ui/Layout";

export function TodayPage() {
  return (
    <View class="flex-1">
      <PageHeader title="Today" />
      <Scroll class="flex-1">
        <PageColumn>
          <Text role="header" class="pt-2 text-[28px] font-semibold text-foreground">
            {today().dateTitle}
          </Text>
          <Text class="pb-2 text-[15px] text-muted-foreground">{today().summary}</Text>
          <Each of={today().needsYou} key={(section) => section.title}>
            {(section) => (
              <View>
                <SectionLabel text={section().title} count={section().rows.length} />
                <Card>
                  <Each of={section().rows} key={(row) => row.conversationId}>
                    {(row) => <TodayRowButton row={row()} />}
                  </Each>
                </Card>
              </View>
            )}
          </Each>
          <If when={today().newSenders.length > 0}>
            <SectionLabel text="New senders" count={today().newSenders.length} />
            <Card>
              <Each of={today().newSenders} key={(sender) => sender.senderAddress}>
                {(sender) => <NewSenderRow sender={sender()} />}
              </Each>
            </Card>
          </If>
          <If when={today().needsYou.length === 0 && today().newSenders.length === 0}>
            <Card>
              <Text class="p-6 text-center text-muted-foreground">All done. Enjoy the quiet.</Text>
            </Card>
          </If>
        </PageColumn>
      </Scroll>
    </View>
  );
}

function TodayRowButton(props: { row: TodayRow }) {
  return (
    <BaseButton
      onPress={() => showConversation(props.row.conversationId)}
      accessibilityLabel={`${props.row.title}, ${props.row.detail}, ${props.row.timeLabel}`}
      class="flex-row items-center gap-2.5 border-t border-border px-4 py-2 first:border-t-0 hover:bg-hover focus-visible:bg-selected"
    >
      <Avatar name={props.row.title} />
      <View class="flex-1 gap-px">
        <Text class="line-clamp-1 text-[13.5px] font-semibold text-foreground">
          {props.row.title}
        </Text>
        <Text class="line-clamp-1 text-[12.5px] text-muted-foreground">
          {props.row.detail}
        </Text>
      </View>
      <Text class="text-xs text-faint">{props.row.timeLabel}</Text>
    </BaseButton>
  );
}

/** Someone who never wrote before: let them in, or hide all their mail. */
function NewSenderRow(props: { sender: NewSender }) {
  const senderAddress = () => props.sender.senderAddress;
  const domain = () => senderAddress().split("@")[1];
  return (
    <View class="flex-row items-center gap-2.5 border-t border-border px-4 py-2 first:border-t-0">
      <Avatar name={props.sender.senderName} />
      <BaseButton
        onPress={() => showConversation(props.sender.conversationId)}
        accessibilityLabel={`${props.sender.senderName}, ${props.sender.subject}`}
        class="flex-1 gap-px rounded-md hover:opacity-80"
      >
        <Text class="line-clamp-1 text-[13.5px] text-foreground">
          <Text class="font-semibold">{props.sender.senderName}</Text>
          <Text class="text-faint">{`  ${senderAddress()}`}</Text>
        </Text>
        <Text class="line-clamp-1 text-[12.5px] text-muted-foreground">{props.sender.subject}</Text>
      </BaseButton>
      <Button label="Allow" onPress={() => perform({ type: "allowSender", senderAddress: senderAddress() })} />
      <Button
        label="Block"
        look="quiet"
        hint={`Hides all mail from ${senderAddress()}`}
        onPress={() => perform({ type: "blockSender", senderAddress: senderAddress() })}
      />
      <Button
        label={`Block ${domain()}`}
        look="quiet"
        hint={`Hides all mail from anyone at ${domain()}`}
        onPress={() => perform({ type: "blockSendersDomain", senderAddress: senderAddress() })}
      />
    </View>
  );
}
