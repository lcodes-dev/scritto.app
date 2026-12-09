// Today: one calm column. What needs the user sits in one card, a group per
// kind; then the bundles, then what is coming up, by day.
import type { JSX } from "nsh";
import { Scroll, Text, View } from "nsh";
import { Button as BaseButton } from "nsh/base";
import { openComposer, writeEmail } from "../Composer";
import type { BundleCard } from "../core-types/BundleCard";
import type { ComingUpEvent } from "../core-types/ComingUpEvent";
import type { PlanRow } from "../core-types/PlanRow";
import type { TodayRow } from "../core-types/TodayRow";
import { LaterPopover } from "../LaterPopover";
import { NewSenderRow } from "../NewSenderRow";
import { addInvitationToCalendar, goToPage, perform, showBundle, showConversation, showEvent, showTodo, sidebar, today } from "../store";
import { Avatar } from "../ui/Avatar";
import { Button } from "../ui/Button";
import { DoneCheck } from "../ui/DoneCheck";
import { Icon, type IconName } from "../ui/Icon";
import { Card, CardGroupLabel, CardHeader, headingFont, PageHeader } from "../ui/Layout";

const nothingNeedsYou = () => today().summary === "Nothing needs you right now";

const SECTION_ICONS: Record<string, IconName> = { "To reply": "reply", "Back from Later": "later", "To read": "mail" };

export function TodayPage() {
  return (
    <View class="flex-1">
      <PageHeader title="Today" />
      <Scroll class="flex-1">
        <View class="w-full self-center px-6 pb-10 pt-6" style={{ maxWidth: 1120 }}>
          <View class="pb-5 pt-2">
            <Text class="pb-1 text-[14.5px] text-muted-foreground">{today().greeting}</Text>
            <Text role="header" class="text-[44px] font-semibold leading-[46px] text-foreground" style={headingFont()}>
              {today().dateTitle}
            </Text>
            <Text class="pt-2 text-[15px] text-muted-foreground">{today().summary}</Text>
          </View>
          <View class="flex-row flex-wrap items-start gap-4">
            <View class="min-w-[420px] flex-[1.75]">
              <Card>
                <CardHeader title="Needs you" count={sidebar().thingsNeedingYou} />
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
                <If when={today().newSenders.length > 0}>
                  <CardGroupLabel
                    text="New senders"
                    count={today().newSenders.length}
                    icon="people"
                    note="First time writing to you"
                  />
                  <Each of={today().newSenders} key={(sender) => sender.senderAddress}>
                    {(sender, index) => <NewSenderRow sender={sender()} isFirst={index() === 0} />}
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
            </View>
            <View class="min-w-[280px] flex-1 gap-4">
              <Card>
                <CardHeader title="Coming up">
                  <Button label="Open the calendar" shortLabel="Calendar" look="quiet" onPress={() => goToPage("calendar")} />
                </CardHeader>
                <Each
                  of={today().comingUp}
                  key={(event) => `${event.eventId} ${event.invitationId} ${event.dayHeading} ${event.timeLabel}`}
                >
                  {(event, index) => (
                    <>
                      <If when={index() === 0 || today().comingUp[index() - 1]?.dayHeading !== event().dayHeading}>
                        <Text role="header" class="border-t border-border px-4 pb-1 pt-3 text-xs text-muted-foreground">
                          {event().dayHeading}
                        </Text>
                      </If>
                      <ComingUpItem event={event()} />
                    </>
                  )}
                </Each>
                <If when={today().comingUp.length === 0}>
                  <Text class="px-4 py-4 text-[12.5px] text-muted-foreground">Nothing in the next two weeks.</Text>
                </If>
              </Card>
              <If when={today().bundles.length > 0}>
                <Card>
                  <CardHeader title="Bundles" />
                  <Each of={today().bundles} key={(card) => card.bundle}>
                    {(card) => <BundleItem card={card()} />}
                  </Each>
                </Card>
              </If>
            </View>
          </View>
        </View>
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
function Kind(props: { icon: IconName; look: string; color: "warn" | "destructive" }) {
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

/** A to-do due today or before, or one of today's reminders: tick it off or move it on. */
function PlanItem(props: { plan: PlanRow; isFirstOfGroup: boolean }) {
  const open = () => showTodo(props.plan.id);
  const markDone = () => perform({ type: "markTodoDone", todoId: props.plan.id });
  const moveOn = () =>
    perform(
      props.plan.isReminder
        ? { type: "remindAgainAt", todoId: props.plan.id, at: today().inAnHour, timeLabel: today().inAnHourLabel }
        : { type: "moveTodoToDay", todoId: props.plan.id, day: today().tomorrow, dayLabel: "Tomorrow" },
    );
  return (
    <TodayItem
      isFirstOfGroup={props.isFirstOfGroup}
      lead={
        props.plan.isReminder ? (
          <Kind icon="bell" look="bg-warn-soft" color="warn" />
        ) : (
          <View class="h-7 w-7 items-center justify-center">
            <DoneCheck isDone={false} colour="#9aa0aa" label={`Tick off ${props.plan.title}`} onChange={markDone} />
          </View>
        )
      }
      title={props.plan.title}
      detail={props.plan.detail}
      timeLabel={props.plan.timeLabel}
      timeIsOverdue={props.plan.isOverdue}
      onOpen={open}
      actions={
        <>
          <If when={props.plan.isReminder}>
            <Button label="Done" icon="done" look="soft" onPress={markDone} />
          </If>
          <Button label={props.plan.isReminder ? "In 1 hour" : "Tomorrow"} icon="later" onPress={moveOn} />
        </>
      }
    />
  );
}

/** An event, or one found in an email that + Add puts in the calendar. */
function ComingUpItem(props: { event: ComingUpEvent }) {
  const invitationId = () => props.event.invitationId;
  return (
    <View class="flex-row items-center gap-3 px-4 py-2 hover:bg-hover">
      <BaseButton
        onPress={() => (invitationId() ? undefined : showEvent(props.event.eventId))}
        accessibilityLabel={`${props.event.title}, ${props.event.dayHeading} ${props.event.timeLabel}`}
        class="flex-1 flex-row items-center gap-3"
      >
        <Text class="line-clamp-1 w-[56px] font-mono text-[12.5px] text-muted-foreground">{props.event.timeLabel}</Text>
        <View
          class={`w-[3px] self-stretch rounded-full ${invitationId() ? "border-l-[3px] border-dotted bg-transparent" : ""}`}
          style={invitationId() ? { borderColor: props.event.colour } : { backgroundColor: props.event.colour }}
        />
        <View class="flex-1 gap-px">
          <Text class="line-clamp-1 text-[13.5px] text-foreground">{props.event.title}</Text>
          <Text class="line-clamp-1 text-xs text-muted-foreground">{props.event.detail}</Text>
        </View>
      </BaseButton>
      <If when={invitationId()}>
        {(id) => (
          <Button
            label={`Add ${props.event.title} to the calendar`}
            shortLabel="Add"
            icon="add"
            onPress={() => addInvitationToCalendar(id())}
          />
        )}
      </If>
    </View>
  );
}

/** A bundle as a row of the Bundles card: how many, from whom; Open, or Clear on hover. */
function BundleItem(props: { card: BundleCard }) {
  const card = () => props.card;
  const countLabel = () => `${card().conversationCount} ${card().name.toLowerCase()}`;
  return (
    <View class={`group flex-row items-center gap-3 px-4 py-2.5 hover:bg-hover border-t border-border`}>
      <BaseButton
        onPress={() => showBundle(card().bundle)}
        accessibilityLabel={`Open ${card().name}`}
        accessibilityHint={`${countLabel()} from ${card().senders}`}
        class="flex-1 flex-row items-center gap-3"
      >
        <Icon name={card().bundle === "notifications" ? "bell" : "newsletter"} size={15} color="faint" />
        <View class="flex-1 gap-px">
          <Text class="text-[13.5px] font-medium text-foreground">{countLabel()}</Text>
          <Text class="line-clamp-1 text-xs text-muted-foreground">{card().senders}</Text>
        </View>
      </BaseButton>
      <View class="opacity-0 group-hover:opacity-100 focus-within:opacity-100">
        <Button
          label="Clear"
          look="quiet"
          hint={`Archive every ${card().name.toLowerCase()} email in the inbox`}
          onPress={() => perform({ type: "archiveBundle", bundle: card().bundle })}
        />
      </View>
    </View>
  );
}
