// Today: one calm column. What needs the user sits in one card, a group per
// kind; then what is coming up, then the bundles.
import type { JSX } from "nsh";
import { Scroll, Text, View } from "nsh";
import { Button as BaseButton } from "nsh/base";
import { openComposer, writeEmail } from "../Composer";
import type { BundleCard } from "../core-types/BundleCard";
import type { ComingUpEvent } from "../core-types/ComingUpEvent";
import type { NewSender } from "../core-types/NewSender";
import type { PlanRow } from "../core-types/PlanRow";
import type { TodayRow } from "../core-types/TodayRow";
import { LaterPopover } from "../LaterPopover";
import { goToPage, perform, showBundle, showConversation, showEvent, showTodo, today } from "../store";
import { Avatar } from "../ui/Avatar";
import { Button } from "../ui/Button";
import { Icon, type IconName } from "../ui/Icon";
import { Card, CardGroupLabel, headingFont, PageColumn, PageHeader, SectionLabel } from "../ui/Layout";

const nothingNeedsYou = () => today().summary === "Nothing needs you right now";

const SECTION_ICONS: Record<string, IconName> = { "Back from Later": "later", "To read": "mail" };

export function TodayPage() {
  return (
    <View class="flex-1">
      <PageHeader title="Today" />
      <Scroll class="flex-1">
        <PageColumn>
          <View class="pb-5 pt-2">
            <Text role="header" class="text-[30px] font-semibold text-foreground" style={headingFont()}>
              {today().dateTitle}
            </Text>
            <Text class="pt-1 text-[15px] text-muted-foreground">{today().summary}</Text>
          </View>
          <SectionLabel text="Needs you" />
          <Card>
            <If when={today().notSent.length > 0}>
              <CardGroupLabel text="Not sent" count={today().notSent.length} icon="warning" />
              <Each of={today().notSent} key={(email) => email.draftId}>
                {(email, index) => (
                  <TodayItem
                    isFirstOfGroup={index() === 0}
                    lead={<Kind icon="warning" look="bg-destructive/10" color="destructive" />}
                    title={email().subject}
                    detail={email().sendProblem}
                    detailIsProblem
                    onOpen={() => openComposer(email().draftId)}
                    actions={<Button label="Open" onPress={() => openComposer(email().draftId)} />}
                  />
                )}
              </Each>
            </If>
            <Each of={today().needsYou} key={(section) => section.title}>
              {(section) => (
                <>
                  <CardGroupLabel
                    text={section().title}
                    count={section().rows.length}
                    icon={SECTION_ICONS[section().title] ?? "mail"}
                  />
                  <Each of={section().rows} key={(row) => row.conversationId}>
                    {(row, index) => <MailItem row={row()} isFirstOfGroup={index() === 0} />}
                  </Each>
                </>
              )}
            </Each>
            <If when={today().noReplyYet.length > 0}>
              <CardGroupLabel text="No reply yet" count={today().noReplyYet.length} icon="reply" />
              <Each of={today().noReplyYet} key={(sent) => sent.messageId}>
                {(sent, index) => (
                  <TodayItem
                    isFirstOfGroup={index() === 0}
                    lead={<Avatar name={sent().recipients} />}
                    title={sent().subject}
                    detail={`To ${sent().recipients}`}
                    timeLabel={sent().timeLabel}
                    onOpen={() => showConversation(sent().conversationId)}
                    actions={
                      <>
                        <Button label="Follow up" icon="reply" look="soft" onPress={() => followUp(sent().messageId)} />
                        <Button
                          label="Done"
                          icon="done"
                          hint="No more reminders for this email"
                          onPress={() => perform({ type: "stopFollowingUp", messageId: sent().messageId })}
                        />
                      </>
                    }
                  />
                )}
              </Each>
            </If>
            <If when={today().newSenders.length > 0}>
              <CardGroupLabel text="New senders" count={today().newSenders.length} icon="people" />
              <Each of={today().newSenders} key={(sender) => sender.senderAddress}>
                {(sender, index) => <NewSenderItem sender={sender()} isFirstOfGroup={index() === 0} />}
              </Each>
            </If>
            <If when={today().todosAndReminders.length > 0}>
              <CardGroupLabel text="To-do and reminders" count={today().todosAndReminders.length} icon="todo" />
              <Each of={today().todosAndReminders} key={(plan) => plan.id}>
                {(plan, index) => <PlanItem plan={plan()} isFirstOfGroup={index() === 0} />}
              </Each>
            </If>
            <If when={nothingNeedsYou()}>
              <Text class="p-6 text-center text-muted-foreground">All done. Enjoy the quiet.</Text>
            </If>
          </Card>
          <SectionLabel text="Coming up" />
          <Card>
            <Each of={today().comingUp} key={(event) => `${event.eventId} ${event.dayLabel} ${event.timeLabel}`}>
              {(event) => <ComingUpItem event={event()} />}
            </Each>
            <BaseButton
              onPress={() => goToPage("calendar")}
              accessibilityLabel="Open the calendar"
              class="flex-row items-center gap-3 border-t border-border px-4 py-2 first:border-t-0 hover:bg-hover"
            >
              <View class="w-[52px]" />
              <Text class="flex-1 pl-[15px] text-[12.5px] text-muted-foreground">
                {today().comingUp.length > 0 ? "Open calendar" : "Nothing in the next two weeks. Open calendar"}
              </Text>
              <Icon name="arrow" size={15} color="faint" />
            </BaseButton>
          </Card>
          <If when={today().bundles.length > 0}>
            <SectionLabel text="Bundles" />
            <View class="flex-row flex-wrap gap-3">
              <Each of={today().bundles} key={(card) => card.bundle}>
                {(card) => <BundleTile card={card()} />}
              </Each>
            </View>
          </If>
        </PageColumn>
      </Scroll>
    </View>
  );
}

function followUp(messageId: string) {
  writeEmail({ type: "reply", messageId, toEveryone: false });
}

/** A row of the "Needs you" card. Its buttons show while the pointer is over it, in place of its time. */
function TodayItem(props: {
  isFirstOfGroup: boolean;
  lead: JSX.Element;
  title: string;
  detail: string;
  detailIsProblem?: boolean;
  timeLabel?: string;
  timeIsOverdue?: boolean;
  onOpen: () => void;
  actions: JSX.Element;
}) {
  return (
    <View class={`group flex-row items-center gap-2.5 px-4 py-[7px] hover:bg-hover ${props.isFirstOfGroup ? "" : "border-t border-border"}`}>
      {props.lead}
      <BaseButton
        onPress={props.onOpen}
        accessibilityLabel={`${props.title}, ${props.detail}${props.timeLabel ? `, ${props.timeLabel}` : ""}`}
        class="flex-1 gap-px rounded-md"
      >
        <View class="flex-row items-center gap-2">
          <Text class="line-clamp-1 flex-1 text-[13.5px] font-semibold text-foreground">{props.title}</Text>
          <If when={props.timeLabel}>
            <Text class={`text-xs group-hover:opacity-0 ${props.timeIsOverdue ? "text-destructive" : "text-faint"}`}>
              {props.timeLabel!}
            </Text>
          </If>
        </View>
        <Text class={`line-clamp-1 text-[12.5px] ${props.detailIsProblem ? "text-destructive" : "text-muted-foreground"}`}>
          {props.detail}
        </Text>
      </BaseButton>
      <View class="absolute bottom-0 right-3 top-0 flex-row items-center gap-1 opacity-0 group-hover:opacity-100 focus-within:opacity-100">
        <View class="flex-row gap-1 rounded-[10px] bg-card p-1">{props.actions}</View>
      </View>
    </View>
  );
}

/** The round coloured mark in front of a to-do, a reminder or an email that wasn't sent. */
function Kind(props: { icon: IconName; look: string; color: "ok" | "warn" | "destructive" }) {
  return (
    <View class={`h-7 w-7 items-center justify-center rounded-full ${props.look}`}>
      <Icon name={props.icon} size={15} color={props.color} />
    </View>
  );
}

function MailItem(props: { row: TodayRow; isFirstOfGroup: boolean }) {
  const conversationId = () => props.row.conversationId;
  return (
    <TodayItem
      isFirstOfGroup={props.isFirstOfGroup}
      lead={<Avatar name={props.row.title} />}
      title={props.row.title}
      detail={props.row.detail}
      timeLabel={props.row.timeLabel}
      onOpen={() => showConversation(conversationId())}
      actions={
        <>
          <Button label="Read" icon="mail" look="soft" onPress={() => showConversation(conversationId())} />
          <LaterPopover conversationId={conversationId()} look="bordered" />
          <Button
            label="Done"
            icon="done"
            hint="Archive"
            onPress={() => perform({ type: "archiveConversation", conversationId: conversationId() })}
          />
        </>
      }
    />
  );
}

/** Someone who never wrote before: let them in, or hide all their mail. */
function NewSenderItem(props: { sender: NewSender; isFirstOfGroup: boolean }) {
  const senderAddress = () => props.sender.senderAddress;
  const domain = () => senderAddress().split("@")[1];
  return (
    <TodayItem
      isFirstOfGroup={props.isFirstOfGroup}
      lead={<Avatar name={props.sender.senderName} />}
      title={`${props.sender.senderName}  @${domain()}`}
      detail={props.sender.subject}
      timeLabel="new"
      onOpen={() => showConversation(props.sender.conversationId)}
      actions={
        <>
          <Button
            label="Allow"
            icon="done"
            look="soft"
            onPress={() => perform({ type: "allowSender", senderAddress: senderAddress() })}
          />
          <Button
            label="Block"
            icon="block"
            hint={`Hides all mail from ${senderAddress()}`}
            onPress={() => perform({ type: "blockSender", senderAddress: senderAddress() })}
          />
          <Button
            label="Block domain"
            icon="block"
            hint={`Hides all mail from anyone at ${domain()}`}
            onPress={() => perform({ type: "blockSendersDomain", senderAddress: senderAddress() })}
          />
        </>
      }
    />
  );
}

/** A to-do due today or before, or one of today's reminders: tick it off or move it on. */
function PlanItem(props: { plan: PlanRow; isFirstOfGroup: boolean }) {
  const open = () => {
    if (props.plan.isTodo) showTodo(props.plan.id);
    else if (props.plan.conversationId) showConversation(props.plan.conversationId);
    else goToPage("calendar");
  };
  const markDone = () =>
    perform(
      props.plan.isTodo
        ? { type: "markTodoDone", todoId: props.plan.id }
        : { type: "markReminderDone", reminderId: props.plan.id },
    );
  const moveOn = () =>
    perform(
      props.plan.isTodo
        ? { type: "moveTodoToDay", todoId: props.plan.id, day: today().tomorrow, dayLabel: "Tomorrow" }
        : {
            type: "remindAgainAt",
            reminderId: props.plan.id,
            at: today().inAnHour,
            timeLabel: today().inAnHourLabel,
          },
    );
  return (
    <TodayItem
      isFirstOfGroup={props.isFirstOfGroup}
      lead={
        props.plan.isTodo ? (
          <Kind icon="todo" look="bg-ok-soft" color="ok" />
        ) : (
          <Kind icon="bell" look="bg-warn-soft" color="warn" />
        )
      }
      title={props.plan.title}
      detail={props.plan.detail}
      timeLabel={props.plan.timeLabel}
      timeIsOverdue={props.plan.isOverdue}
      onOpen={open}
      actions={
        <>
          <Button label="Done" icon="done" look="soft" onPress={markDone} />
          <Button label={props.plan.isTodo ? "Tomorrow" : "In 1 hour"} icon="later" onPress={moveOn} />
        </>
      }
    />
  );
}

function ComingUpItem(props: { event: ComingUpEvent }) {
  const detail = () => [props.event.dayLabel, props.event.detail].filter(Boolean).join(" · ");
  return (
    <BaseButton
      onPress={() => showEvent(props.event.eventId)}
      accessibilityLabel={`${props.event.title}, ${props.event.dayLabel} ${props.event.timeLabel}`}
      class="flex-row items-center gap-3 border-t border-border px-4 py-2.5 first:border-t-0 hover:bg-hover"
    >
      <Text class="w-[52px] text-right text-[13px] font-medium text-muted-foreground">{props.event.timeLabel}</Text>
      <View class="w-[3px] self-stretch rounded-full" style={{ backgroundColor: props.event.colour }} />
      <View class="flex-1 gap-px">
        <Text class="line-clamp-1 text-[13.5px] text-foreground">{props.event.title}</Text>
        <Text class="line-clamp-1 text-xs text-muted-foreground">{detail()}</Text>
      </View>
    </BaseButton>
  );
}

/** A bundle as a card of its own: how many, from whom, and Open or Clear. */
function BundleTile(props: { card: BundleCard }) {
  const card = () => props.card;
  const countLabel = () => `${card().conversationCount} ${card().name.toLowerCase()}`;
  return (
    <View class="min-w-[240px] flex-1 flex-row items-center gap-3 rounded-(--radius-card) border border-border bg-card px-3.5 py-[11px] shadow-sm">
      <View class="h-[38px] w-[38px] items-center justify-center rounded-[10px] bg-primary-soft">
        <Icon name={card().bundle === "notifications" ? "bell" : "newsletter"} color="primary-soft-foreground" />
      </View>
      <View class="flex-1 gap-px">
        <Text class="text-[14.5px] font-semibold text-foreground">{countLabel()}</Text>
        <Text class="line-clamp-1 text-xs text-muted-foreground">{card().senders}</Text>
      </View>
      <Button label={`Open ${card().name}`} shortLabel="Open" onPress={() => showBundle(card().bundle)} />
      <Button
        label="Clear"
        look="quiet"
        hint={`Archive every ${card().name.toLowerCase()} email in the inbox`}
        onPress={() => perform({ type: "archiveBundle", bundle: card().bundle })}
      />
    </View>
  );
}
