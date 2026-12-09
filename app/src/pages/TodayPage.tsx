// Today: the date in the header, then one "Up next" queue (what needs the user now, then
// what can wait) beside a column with the agenda, the new senders and the bundles.
import type { JSX } from "nsh";
import { Scroll, Text, View } from "nsh";
import { Button as BaseButton } from "nsh/base";
import { openComposer, writeEmail } from "../Composer";
import type { BundleCard } from "../core-types/BundleCard";
import type { ComingUpEvent } from "../core-types/ComingUpEvent";
import type { PlanRow } from "../core-types/PlanRow";
import type { TodayRow } from "../core-types/TodayRow";
import { LaterPopover } from "../LaterPopover";
import { addInvitationToCalendar, goToPage, perform, showBundle, showConversation, showEvent, showTodo, today } from "../store";
import { Avatar } from "../ui/Avatar";
import { Button } from "../ui/Button";
import { DoneCheck } from "../ui/DoneCheck";
import { Icon, type IconName } from "../ui/Icon";
import { PageHeader, TitledCard } from "../ui/Layout";

/** How many events the agenda shows before "Open calendar". */
const AGENDA_LENGTH = 8;

const nothingNeedsYou = () => today().summary === "Nothing needs you right now";

/** Mail to read can wait; everything else in "Needs you" is for now. */
const sectionsForNow = () => today().needsYou.filter((section) => section.title !== "To read");
const mailToRead = () => today().needsYou.find((section) => section.title === "To read")?.rows ?? [];

const countForNow = () =>
  today().notSent.length +
  sectionsForNow().reduce((count, section) => count + section.rows.length, 0) +
  today().noReplyYet.length +
  today().todosAndReminders.length;

export function TodayPage() {
  return (
    <View class="flex-1">
      <PageHeader title={today().dateTitle} subtitle={`${today().greeting} · ${today().summary}`} />
      <Scroll class="flex-1">
        <View class="flex-row flex-wrap items-start gap-4 px-5 pb-10 pt-5">
          <View class="min-w-[380px] max-w-[680px] flex-1 basis-[460px]">
            <UpNext />
          </View>
          <View class="min-w-[280px] max-w-[680px] flex-1 basis-[280px] gap-4 min-[1000px]:max-w-[320px]">
            <Agenda />
            <If when={today().newSenders.length > 0}>
              <NewSendersCard />
            </If>
            <If when={today().bundles.length > 0}>
              <TitledCard title="Bundles">
                <Each of={today().bundles} key={(card) => card.bundle}>
                  {(card) => <BundleItem card={card()} />}
                </Each>
              </TitledCard>
            </If>
          </View>
        </View>
      </Scroll>
    </View>
  );
}

function UpNext() {
  return (
    <TitledCard title="Up next">
      <If when={countForNow() > 0}>
        <GroupLabel text="Now" count={countForNow()} />
        <Each of={today().notSent} key={(email) => email.draftId}>
          {(email) => (
            <UpNextItem
              lead={<Kind icon="warning" look="bg-destructive/10" color="destructive" />}
              title={email().subject}
              detail={email().sendProblem}
              detailIsProblem
              onOpen={() => openComposer(email().draftId)}
              actions={<Button label="Open" look="primary" onPress={() => openComposer(email().draftId)} />}
            />
          )}
        </Each>
        <Each of={sectionsForNow()} key={(section) => section.title}>
          {(section) => (
            <Each of={section().rows} key={(row) => row.conversationId}>
              {(row) => <MailItem row={row()} mainAction="reply" />}
            </Each>
          )}
        </Each>
        <Each of={today().noReplyYet} key={(sent) => sent.messageId}>
          {(sent) => (
            <UpNextItem
              lead={<Kind icon="later" look="bg-warn-soft" color="warn" />}
              title={sent().recipients}
              titleNote={sent().subject}
              detail="No reply yet"
              detailIsWaiting
              timeLabel={sent().timeLabel}
              onOpen={() => showConversation(sent().conversationId)}
              actions={
                <>
                  <Button
                    label="Done"
                    hint="No more reminders for this email"
                    onPress={() => perform({ type: "stopFollowingUp", messageId: sent().messageId })}
                  />
                  <Button
                    label="Follow up"
                    look="primary"
                    onPress={() => writeEmail({ type: "reply", messageId: sent().messageId, toEveryone: false })}
                  />
                </>
              }
            />
          )}
        </Each>
        <Each of={today().todosAndReminders} key={(plan) => plan.id}>
          {(plan) => <PlanItem plan={plan()} />}
        </Each>
      </If>
      <If when={mailToRead().length > 0}>
        <GroupLabel text="Later" count={mailToRead().length} />
        <Each of={mailToRead()} key={(row) => row.conversationId}>
          {(row) => <MailItem row={row()} mainAction="read" />}
        </Each>
      </If>
      <If when={nothingNeedsYou()}>
        <Text class="p-8 text-center text-muted-foreground">All done. Enjoy the quiet.</Text>
      </If>
    </TitledCard>
  );
}

function GroupLabel(props: { text: string; count: number }) {
  return (
    <View role="header" class="flex-row items-center gap-2 border-b border-border px-4 pb-1.5 pt-3">
      <Text class="text-[12.5px] font-medium text-muted-foreground">{props.text}</Text>
      <Text class="text-[12.5px] text-faint">{String(props.count)}</Text>
    </View>
  );
}

/** A row of Up next. Its buttons show while the pointer is over it, in place of its time. */
function UpNextItem(props: {
  lead: JSX.Element;
  title: string;
  titleNote?: string;
  detail: string;
  detailIsProblem?: boolean;
  detailIsWaiting?: boolean;
  timeLabel?: string;
  timeIsOverdue?: boolean;
  onOpen: () => void;
  actions: JSX.Element;
}) {
  const detailColour = () =>
    props.detailIsProblem ? "text-destructive" : props.detailIsWaiting ? "text-warn" : "text-muted-foreground";
  return (
    <View class="group flex-row items-center gap-3 border-b border-border px-4 py-2 last:border-b-0 hover:bg-hover">
      <View class="w-7 items-center">{props.lead}</View>
      <BaseButton
        onPress={props.onOpen}
        accessibilityLabel={`${props.title}, ${props.titleNote ?? ""} ${props.detail}${props.timeLabel ? `, ${props.timeLabel}` : ""}`}
        class="flex-1 gap-0.5 rounded-md"
      >
        <Text class="line-clamp-1 text-[13.5px] font-medium text-foreground">
          {props.title}
          <Text class="font-normal text-muted-foreground">{props.titleNote ? `  ${props.titleNote}` : ""}</Text>
        </Text>
        <Text class={`line-clamp-1 text-[12.5px] ${detailColour()}`}>{props.detail}</Text>
      </BaseButton>
      <If when={props.timeLabel}>
        <Text class={`font-mono text-xs group-hover:opacity-0 ${props.timeIsOverdue ? "text-destructive" : "text-faint"}`}>
          {props.timeLabel!}
        </Text>
      </If>
      <View class="absolute bottom-0 right-3 top-0 flex-row items-center opacity-0 group-hover:opacity-100 focus-within:opacity-100">
        <View class="flex-row gap-1 rounded-[10px] bg-card p-1">{props.actions}</View>
      </View>
    </View>
  );
}

/** The round coloured mark in front of a reminder, a sent email waiting for a reply, or one that wasn't sent. */
function Kind(props: { icon: IconName; look: string; color: "warn" | "destructive" }) {
  return (
    <View class={`h-7 w-7 items-center justify-center rounded-full ${props.look}`}>
      <Icon name={props.icon} size={15} color={props.color} />
    </View>
  );
}

function MailItem(props: { row: TodayRow; mainAction: "reply" | "read" }) {
  const conversationId = () => props.row.conversationId;
  return (
    <UpNextItem
      lead={<Avatar name={props.row.title} logo={props.row.senderLogo} />}
      title={props.row.title}
      detail={props.row.detail}
      timeLabel={props.row.timeLabel}
      onOpen={() => showConversation(conversationId())}
      actions={
        <>
          <LaterPopover conversationId={conversationId()} look="quiet" />
          <Button
            label="Done"
            look="quiet"
            hint="Archive"
            onPress={() => perform({ type: "archiveConversation", conversationId: conversationId() })}
          />
          <Button
            label={props.mainAction === "reply" ? "Reply" : "Read"}
            look="primary"
            onPress={() => showConversation(conversationId())}
          />
        </>
      }
    />
  );
}

/** A to-do due today or before, or one of today's reminders: tick it off or move it on. */
function PlanItem(props: { plan: PlanRow }) {
  const markDone = () => perform({ type: "markTodoDone", todoId: props.plan.id });
  const moveOn = () =>
    perform(
      props.plan.isReminder
        ? { type: "remindAgainAt", todoId: props.plan.id, at: today().inAnHour, timeLabel: today().inAnHourLabel }
        : { type: "moveTodoToDay", todoId: props.plan.id, day: today().tomorrow, dayLabel: "Tomorrow" },
    );
  return (
    <UpNextItem
      lead={
        props.plan.isReminder ? (
          <Kind icon="bell" look="bg-warn-soft" color="warn" />
        ) : (
          <DoneCheck isDone={false} colour="#a59d91" label={`Tick off ${props.plan.title}`} onChange={markDone} />
        )
      }
      title={props.plan.title}
      detail={props.plan.isOverdue ? `Overdue · ${props.plan.detail}` : props.plan.detail}
      detailIsProblem={props.plan.isOverdue}
      timeLabel={props.plan.isOverdue ? undefined : props.plan.timeLabel}
      onOpen={() => showTodo(props.plan.id)}
      actions={
        <>
          <Button label={props.plan.isReminder ? "In 1 hour" : "Tomorrow"} look="quiet" onPress={moveOn} />
          <Button label="Done" look="primary" onPress={markDone} />
        </>
      }
    />
  );
}

function Agenda() {
  const events = () => today().comingUp.slice(0, AGENDA_LENGTH);
  return (
    <TitledCard
      title="Agenda"
      right={<Button label="Open the calendar" shortLabel="Week" look="quiet" onPress={() => goToPage("calendar")} />}
    >
      <View class="py-1.5">
        <Each of={events()} key={(event) => `${event.eventId} ${event.invitationId} ${event.dayHeading} ${event.timeLabel}`}>
          {(event, index) => (
            <>
              <If when={index() === 0 ? event().dayHeading !== "Today" : events()[index() - 1]?.dayHeading !== event().dayHeading}>
                <Text role="header" class="px-4 pb-1 pt-3 text-xs text-muted-foreground">
                  {event().dayHeading}
                </Text>
              </If>
              <AgendaItem event={event()} />
            </>
          )}
        </Each>
        <If when={events().length === 0}>
          <Text class="px-4 py-3 text-[12.5px] text-muted-foreground">Nothing in the next two weeks.</Text>
        </If>
      </View>
    </TitledCard>
  );
}

/** An event, or one found in an email that Add puts in the calendar. */
function AgendaItem(props: { event: ComingUpEvent }) {
  const invitationId = () => props.event.invitationId;
  return (
    <View class="flex-row items-start gap-3 px-4 py-1.5">
      <BaseButton
        onPress={() => (invitationId() ? undefined : showEvent(props.event.eventId))}
        accessibilityLabel={`${props.event.title}, ${props.event.dayHeading} ${props.event.timeLabel}`}
        class="flex-1 flex-row items-stretch gap-3 rounded-md"
      >
        <Text class="w-11 pt-px text-right font-mono text-[12px] text-muted-foreground">{props.event.timeLabel}</Text>
        <View
          class={`w-[3px] rounded-full ${invitationId() ? "border-l-[3px] border-dotted bg-transparent" : ""}`}
          style={invitationId() ? { borderColor: props.event.colour } : { backgroundColor: props.event.colour }}
        />
        <View class="flex-1 gap-px">
          <Text class="line-clamp-1 text-[13.5px] font-medium text-foreground">{props.event.title}</Text>
          <Text class="line-clamp-1 text-xs text-muted-foreground">{props.event.detail}</Text>
          <If when={invitationId()}>
            {(id) => (
              <View class="flex-row pt-1.5">
                <Button
                  label={`Add ${props.event.title} to the calendar`}
                  shortLabel="Add"
                  look="soft"
                  onPress={() => addInvitationToCalendar(id())}
                />
              </View>
            )}
          </If>
        </View>
      </BaseButton>
    </View>
  );
}

/** Who wrote for the first time, in one line, and Review to let them in or block them. */
function NewSendersCard() {
  const senders = () => today().newSenders;
  const names = () => {
    const shown = senders().slice(0, 2).map((sender) => sender.senderName);
    const more = senders().length - shown.length;
    return more > 0 ? `${shown.join(", ")} and ${more} more` : shown.join(" and ");
  };
  return (
    <TitledCard
      title="New senders"
      count={senders().length}
      right={<Button label="Review new senders" shortLabel="Review" onPress={() => goToPage("newSenders")} />}
    >
      <View class="flex-row items-center gap-3 px-4 py-3">
        <View class="flex-row">
          <Each of={senders().slice(0, 3)} key={(sender) => sender.senderAddress}>
            {(sender, index) => (
              <View class={`rounded-full border-2 border-card ${index() > 0 ? "-ml-2" : ""}`}>
                <Avatar name={sender().senderName} size={24} />
              </View>
            )}
          </Each>
        </View>
        <Text class="line-clamp-2 flex-1 text-[12.5px] text-muted-foreground">{names()}</Text>
      </View>
    </TitledCard>
  );
}

/** A bundle as one row: how many, from whom; it opens the bundle, Clear archives it. */
function BundleItem(props: { card: BundleCard }) {
  const card = () => props.card;
  return (
    <View class="group flex-row items-center gap-3 border-b border-border px-4 py-2.5 last:border-b-0 hover:bg-hover">
      <BaseButton
        onPress={() => showBundle(card().bundle)}
        accessibilityLabel={`Open ${card().name}`}
        accessibilityHint={`${card().conversationCount} from ${card().senders}`}
        class="flex-1 flex-row items-center gap-3"
      >
        <Icon name={card().bundle === "notifications" ? "bell" : "newsletter"} size={15} color="muted-foreground" />
        <View class="flex-1 gap-px">
          <Text class="text-[13.5px] font-medium text-foreground">{`${card().conversationCount} ${card().name.toLowerCase()}`}</Text>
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
