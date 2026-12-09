// Calendar: a week of hours or a month of days over the whole width, the calendars
// to show in a menu, meetings found in mail to add, and Join with an offer to take
// notes for the call. The picked event opens on the right.
import { openUrl, Scroll, signal, Text, View } from "nsh";
import { Button as BaseButton, Checkbox, Popover, Switch } from "nsh/base";
import { AddCalendarDialog } from "../AddCalendarDialog";
import type { CalendarChoice } from "../core-types/CalendarChoice";
import type { CalendarDay } from "../core-types/CalendarDay";
import type { FoundMeeting } from "../core-types/FoundMeeting";
import type { ShownEvent } from "../core-types/ShownEvent";
import { EventPanel } from "../EventPanel";
import {
  addEvent,
  addInvitationToCalendar,
  calendar,
  calendarView,
  changeCalendarView,
  goToPage,
  ignoreInvitation,
  settings,
  showCalendar,
  showEvent,
  showTodo,
  shownEvent,
  startMeetingNote,
  switchCalendarSetting,
  switchSetting,
} from "../store";
import { Button } from "../ui/Button";
import { Icon } from "../ui/Icon";
import { PageHeader } from "../ui/Layout";
import { MENU_POPUP_CLASS } from "../ui/TextMenuItem";

/** The call just joined, while Scritto asks whether to take notes for it. */
const joinedEvent = signal<ShownEvent | null>(null);

function join(event: ShownEvent) {
  openUrl(event.joinAddress!);
  const alwaysTakesNotes = settings().switches.find((choice) => choice.setting === "meeting_notes_on_join")?.isOn;
  if (alwaysTakesNotes) startMeetingNote(event.eventId);
  else joinedEvent.set(event);
}

const HOUR_HEIGHT = 48;
const MINUTE_HEIGHT = HOUR_HEIGHT / 60;
const HOURS = Array.from({ length: 24 }, (_, hour) => hour);
const FIRST_HOUR_SHOWN = 7;
const EVENTS_SHOWN_IN_A_MONTH_DAY = 3;

export function CalendarPage() {
  const isAddingCalendar = signal(false);
  const isWeek = () => calendarView().kind === "week";
  return (
    <View class="flex-1">
      <PageHeader title={calendar().title}>
        <Button label="Today" onPress={() => changeCalendarView({ ...calendarView(), day: calendar().today })} />
        <Button
          label="Previous"
          icon="back"
          look="quiet"
          hideLabel
          onPress={() => changeCalendarView({ ...calendarView(), day: calendar().previousDay })}
        />
        <Button
          label="Next"
          icon="next"
          look="quiet"
          hideLabel
          onPress={() => changeCalendarView({ ...calendarView(), day: calendar().nextDay })}
        />
        <View class="flex-row rounded-(--radius) border border-border bg-card p-0.5">
          <ViewToggle label="Week" isChosen={isWeek()} onPress={() => changeCalendarView({ ...calendarView(), kind: "week" })} />
          <ViewToggle label="Month" isChosen={!isWeek()} onPress={() => changeCalendarView({ ...calendarView(), kind: "month" })} />
        </View>
        <CalendarsMenu onAddCalendar={() => isAddingCalendar.set(true)} />
        <Button
          label="Event"
          icon="add"
          look="primary"
          onPress={() => addEvent({ title: "New event", day: calendarView().day || calendar().today, starts: "09:00", fromMessageId: null })}
        />
      </PageHeader>
      <View class="flex-1 bg-card">
        <If when={isWeek()} else={<MonthGrid />}>
          <WeekGrid />
        </If>
        <Each of={calendar().calendarAccounts.filter((account) => account.syncProblem)} key={(account) => account.calendarAccountId}>
          {(account) => (
            <Text class="border-t border-border px-4 py-1.5 text-[11.5px] text-destructive">{`${account().userName}: ${account().syncProblem}`}</Text>
          )}
        </Each>
        <If when={joinedEvent()}>{(event) => <TakeNotesCard event={event()} />}</If>
        <If when={shownEvent()}>
          <View class="absolute bottom-2.5 right-2.5 top-2.5 w-[360px] max-w-[94%] rounded-(--radius-card) border border-border bg-card shadow-xl">
            {/* Keyed by the event, so its fields start over when another one is picked. */}
            <Each of={[shownEvent()!]} key={(event) => event.eventId}>
              {(event) => <EventPanel event={event()} />}
            </Each>
          </View>
        </If>
      </View>
      <AddCalendarDialog isOpen={isAddingCalendar()} onClose={() => isAddingCalendar.set(false)} />
    </View>
  );
}

/** After Join: start the call's notes, linked to it and its email, or not now. */
function TakeNotesCard(props: { event: ShownEvent }) {
  const alwaysTakesNotes = () => settings().switches.find((choice) => choice.setting === "meeting_notes_on_join")?.isOn ?? false;
  return (
    <View class="absolute bottom-5 right-5 w-[340px] gap-2.5 rounded-(--radius-card) border border-border bg-card p-4 shadow-xl">
      <View class="flex-row items-center gap-2">
        <Icon name="note" size={15} color="foreground" />
        <Text class="text-[14px] font-semibold text-foreground">Take notes for this call?</Text>
      </View>
      <Text class="text-[12.5px] text-muted-foreground">
        Starts a note with the agenda from the invite, linked to the call and its email.
      </Text>
      <View class="flex-row items-center gap-2 border-t border-border pt-2.5">
        <Switch
          checked={alwaysTakesNotes()}
          onChange={({ checked }) => switchSetting("meeting_notes_on_join", checked)}
          accessibilityLabel="Always for calls I join"
          trackClass="h-4 w-7 justify-center rounded-full bg-border px-0.5 checked:bg-primary"
          thumbClass="h-3 w-3 rounded-full bg-white shadow-sm checked:translate-x-3"
        />
        <Text class="flex-1 text-xs text-muted-foreground">Always for calls I join</Text>
        <Button label="Not now" look="quiet" onPress={() => joinedEvent.set(null)} />
        <Button
          label="Start note"
          look="primary"
          onPress={() => {
            joinedEvent.set(null);
            startMeetingNote(props.event.eventId);
          }}
        />
      </View>
    </View>
  );
}

/** Which calendars show, what else the calendar shows, and adding a calendar. */
function CalendarsMenu(props: { onAddCalendar: () => void }) {
  const isOpen = signal(false);
  return (
    <Popover
      open={isOpen()}
      onOpenChange={({ open }) => isOpen.set(open)}
      align="end"
      offset={6}
      popupClass={`${MENU_POPUP_CLASS} w-[280px] gap-0.5`}
      trigger={
        <View accessibilityLabel="Calendars" class="h-7 flex-row items-center gap-1.5 rounded-(--radius) border border-border bg-card px-2.5 hover:bg-hover">
          <View class="flex-row">
            <Each of={calendar().calendars.filter((choice) => choice.isShown).slice(0, 4)} key={(choice) => choice.calendarId}>
              {(choice, index) => (
                <View
                  class={`h-2.5 w-2.5 rounded-full border border-card ${index() > 0 ? "-ml-1" : ""}`}
                  style={{ backgroundColor: choice().colour }}
                />
              )}
            </Each>
          </View>
          <Text class="text-[13px] font-medium text-foreground">Calendars</Text>
          <Icon name="chevronDown" size={13} />
        </View>
      }
    >
      <Each of={calendar().calendars} key={(choice) => choice.calendarId}>
        {(choice) => <CalendarToggle choice={choice()} />}
      </Each>
      <View class="my-1 h-px bg-border" />
      <ViewMenuItem label="To-dos with a date" setting="calendar_todos" isOn={calendar().showsTodos} />
      <ViewMenuItem label="Reminders" setting="calendar_reminders" isOn={calendar().showsReminders} />
      <View class="my-1 h-px bg-border" />
      <BaseButton
        onPress={() => {
          isOpen.set(false);
          props.onAddCalendar();
        }}
        accessibilityLabel="Add a calendar"
        class="h-8 flex-row items-center gap-2 rounded-md px-2 hover:bg-hover"
      >
        <Icon name="add" size={14} />
        <Text class="text-[13px] text-foreground">Add a calendar…</Text>
      </BaseButton>
    </Popover>
  );
}

const todosLabel = (count: number) => (count === 1 ? "1 to-do" : `${count} to-dos`);

function ViewMenuItem(props: { label: string; setting: string; isOn: boolean }) {
  return (
    <BaseButton
      onPress={() => switchCalendarSetting(props.setting, !props.isOn)}
      selected={props.isOn}
      accessibilityLabel={props.label}
      class="h-8 flex-row items-center gap-2 rounded-md px-2 hover:bg-hover focus:bg-hover"
    >
      <View class="w-4">
        <If when={props.isOn}>
          <Icon name="done" size={14} color="foreground" />
        </If>
      </View>
      <Text class="text-[13px] text-foreground">{props.label}</Text>
    </BaseButton>
  );
}

function ViewToggle(props: { label: string; isChosen: boolean; onPress: () => void }) {
  return (
    <BaseButton
      onPress={props.onPress}
      selected={props.isChosen}
      accessibilityLabel={`${props.label} view`}
      class="h-6 justify-center rounded-md px-2.5 hover:bg-hover selected:bg-selected"
    >
      <Text class={`text-[12.5px] text-foreground ${props.isChosen ? "font-semibold" : ""}`}>{props.label}</Text>
    </BaseButton>
  );
}

function CalendarToggle(props: { choice: CalendarChoice }) {
  return (
    <View class="flex-row items-center gap-2 px-1 py-1">
      <Checkbox
        checked={props.choice.isShown}
        onChange={({ checked }) => showCalendar(props.choice.calendarId, checked)}
        accessibilityLabel={`Show ${props.choice.name}`}
        hitSlop={4}
        indicatorClass="h-3.5 w-3.5 items-center justify-center rounded-[4px] border-[1.5px]"
        indicatorStyle={{
          borderColor: props.choice.colour,
          backgroundColor: props.choice.isShown ? props.choice.colour : "transparent",
        }}
        indicator={props.choice.isShown ? <Icon name="done" size={10} color="primary-foreground" /> : undefined}
      />
      <View class="flex-1">
        <Text class="line-clamp-1 text-[12.5px] text-foreground">{props.choice.name}</Text>
        <Text class="line-clamp-1 text-[11px] text-faint">{props.choice.detail}</Text>
      </View>
    </View>
  );
}

function WeekGrid() {
  const days = () => calendar().days;
  const hasAllDayItems = () =>
    days().some((day) => day.allDayEvents.length > 0 || day.todos.length > 0);
  return (
    <View class="flex-1">
      <View class="flex-row border-b border-border bg-card pl-12">
        <Each of={days()} key={(day) => day.day}>
          {(day) => (
            <View class="flex-1 items-center gap-px border-l border-border py-1.5">
              <Text class={`text-[11px] ${day().isToday ? "font-semibold text-primary" : "text-faint"}`}>
                {day().weekdayLabel}
              </Text>
              <View class={`h-7 w-7 items-center justify-center rounded-full ${day().isToday ? "bg-primary" : ""}`}>
                <Text
                  class={`text-[15px] font-semibold ${day().isToday ? "text-primary-foreground" : day().isPast ? "text-faint" : "text-foreground"}`}
                >
                  {day().numberLabel}
                </Text>
              </View>
            </View>
          )}
        </Each>
      </View>
      <If when={hasAllDayItems()}>
        <View class="flex-row border-b border-border pl-12">
          <Each of={days()} key={(day) => day.day}>
            {(day) => (
              <View class="flex-1 gap-0.5 border-l border-border p-0.5">
                <Each of={day().allDayEvents} key={(event) => event.eventId}>
                  {(event) => <AllDayEvent event={event()} />}
                </Each>
                <If when={day().todos.length > 0}>
                  <BaseButton
                    onPress={() => goToPage("todo")}
                    accessibilityLabel={`${todosLabel(day().todos.length)} on ${day().weekdayLabel} ${day().numberLabel}`}
                    class="flex-row items-center gap-1 rounded px-1 py-0.5 hover:bg-hover"
                  >
                    <View class="h-2.5 w-2.5 rounded-full border-[1.5px] border-faint" />
                    <Text class="text-[11.5px] text-muted-foreground">{todosLabel(day().todos.length)}</Text>
                  </BaseButton>
                </If>
              </View>
            )}
          </Each>
        </View>
      </If>
      <Scroll class="flex-1" contentOffset={{ y: FIRST_HOUR_SHOWN * HOUR_HEIGHT }}>
        <View class="flex-row" style={{ height: 24 * HOUR_HEIGHT }}>
          <View class="w-12">
            <Each of={HOURS} key={(hour) => hour}>
              {(hour) => (
                <View style={{ height: HOUR_HEIGHT }} class="items-end pr-1.5">
                  <If when={hour() > 0}>
                    <Text class="-mt-[7px] text-[10.5px] text-faint">{`${String(hour()).padStart(2, "0")}:00`}</Text>
                  </If>
                </View>
              )}
            </Each>
          </View>
          <Each of={days()} key={(day) => day.day}>
            {(day) => <DayColumn day={day()} />}
          </Each>
        </View>
      </Scroll>
    </View>
  );
}

/** One day of the week: an empty hour adds an event there when pressed. */
function DayColumn(props: { day: CalendarDay }) {
  return (
    <View class={`flex-1 border-l border-border ${props.day.isPast ? "bg-sidebar" : ""}`}>
      <Each of={HOURS} key={(hour) => hour}>
        {(hour) => (
          <BaseButton
            onPress={() =>
              addEvent({ title: "New event", day: props.day.day, starts: `${String(hour()).padStart(2, "0")}:00`, fromMessageId: null })
            }
            accessibilityLabel={`Add an event on ${props.day.weekdayLabel} ${props.day.numberLabel} at ${hour()}:00`}
            style={{ height: HOUR_HEIGHT }}
            class="border-t border-border hover:bg-hover"
          />
        )}
      </Each>
      <Each of={props.day.timedEvents} key={(event) => event.eventId}>
        {(event) => <TimedEvent event={event()} />}
      </Each>
      <Each of={props.day.foundInMail} key={(meeting) => meeting.invitationId}>
        {(meeting) => <FoundMeetingBlock meeting={meeting()} />}
      </Each>
      <Each of={props.day.reminders} key={(reminder) => reminder.todoId}>
        {(reminder) => (
          <BaseButton
            onPress={() => showTodo(reminder().todoId)}
            accessibilityLabel={`Reminder: ${reminder().title}, ${reminder().timeLabel}`}
            class="absolute left-0.5 right-0.5 flex-row items-center gap-1 rounded-full bg-warn-soft px-1.5 py-px"
            style={{ top: reminder().minute * MINUTE_HEIGHT - 8 }}
          >
            <Icon name="bell" size={11} color="warn" />
            <Text class="line-clamp-1 flex-1 text-[10.5px] font-medium text-warn">{`${reminder().timeLabel} ${reminder().title}`}</Text>
          </BaseButton>
        )}
      </Each>
      <If when={props.day.nowMinute}>
        {(minute) => (
          <View class="absolute left-0 right-0 h-0.5 bg-destructive" style={{ top: minute() * MINUTE_HEIGHT }}>
            <View class="-ml-1 -mt-[3px] h-2 w-2 rounded-full bg-destructive" />
          </View>
        )}
      </If>
    </View>
  );
}

function TimedEvent(props: { event: ShownEvent }) {
  const event = () => props.event;
  const isPicked = () => shownEvent()?.eventId === event().eventId;
  const height = () => Math.max((event().bottomMinute - event().topMinute) * MINUTE_HEIGHT - 2, 16);
  const width = () => 100 / event().laneCount;
  return (
    <BaseButton
      onPress={() => showEvent(event().eventId)}
      accessibilityLabel={`${event().title}, ${event().timeLabel}${event().location ? `, ${event().location}` : ""}`}
      class={`absolute overflow-hidden rounded-md border-l-[3px] px-1.5 py-0.5 ${isPicked() ? "opacity-100" : "hover:opacity-90"}`}
      style={{
        top: event().topMinute * MINUTE_HEIGHT + 1,
        height: height(),
        left: `${event().lane * width()}%`,
        width: `${width() - 1}%`,
        borderColor: event().colour,
        backgroundColor: `${event().colour}${isPicked() ? "40" : "22"}`,
      }}
    >
      <View class="flex-row items-center gap-1">
        <Text class="line-clamp-1 flex-1 text-[11.5px] font-semibold text-foreground">{event().title}</Text>
        <If when={event().isFromEmail}>
          <Icon name="mail" size={10} color="muted-foreground" />
        </If>
        <If when={event().repeats}>
          <Icon name="repeat" size={10} color="muted-foreground" />
        </If>
      </View>
      <If when={height() > 30}>
        <View class="flex-row items-center gap-1">
          <Text class="line-clamp-1 flex-1 text-[10.5px] text-muted-foreground">
            {event().location ? `${event().timeLabel} · ${event().location}` : event().timeLabel}
          </Text>
          <If when={event().isStarting && event().joinAddress}>
            <BaseButton
              onPress={() => join(event())}
              accessibilityLabel={`Join ${event().title}`}
              class="rounded-[5px] bg-primary px-1.5 py-px hover:opacity-90"
            >
              <Text class="text-[10.5px] font-semibold text-primary-foreground">Join</Text>
            </BaseButton>
          </If>
        </View>
      </If>
    </BaseButton>
  );
}

/** A meeting an email invites to, drawn dashed where it would go: Add or Ignore. */
function FoundMeetingBlock(props: { meeting: FoundMeeting }) {
  const height = () => Math.max((props.meeting.bottomMinute - props.meeting.topMinute) * MINUTE_HEIGHT - 2, 52);
  return (
    <View
      class="absolute left-0.5 right-0.5 gap-0.5 overflow-hidden rounded-md border border-dashed border-primary/60 bg-card px-1.5 py-1"
      style={{ top: props.meeting.topMinute * MINUTE_HEIGHT + 1, height: height() }}
    >
      <View class="flex-row items-center gap-1">
        <Icon name="mail" size={10} color="primary" />
        <Text class="line-clamp-1 flex-1 text-[10.5px] text-primary">{`From ${props.meeting.senderName}`}</Text>
      </View>
      <Text class="line-clamp-1 text-[11.5px] font-semibold text-foreground">{props.meeting.title}</Text>
      <Text class="line-clamp-1 text-[10.5px] text-muted-foreground">
        {props.meeting.location ? `${props.meeting.timeLabel} · ${props.meeting.location}` : props.meeting.timeLabel}
      </Text>
      <View class="flex-1" />
      <View class="flex-row flex-wrap gap-1">
        <Button
          label={`Add ${props.meeting.title} to the calendar`}
          shortLabel="Add"
          look="primary"
          onPress={() => addInvitationToCalendar(props.meeting.invitationId)}
        />
        <Button label="Ignore" look="quiet" onPress={() => ignoreInvitation(props.meeting.invitationId)} />
      </View>
    </View>
  );
}

function AllDayEvent(props: { event: ShownEvent }) {
  return (
    <BaseButton
      onPress={() => showEvent(props.event.eventId)}
      accessibilityLabel={`${props.event.title}, all day`}
      class="rounded px-1.5 py-0.5"
      style={{ backgroundColor: `${props.event.colour}33` }}
    >
      <Text class="line-clamp-1 text-[11.5px] font-medium text-foreground">{props.event.title}</Text>
    </BaseButton>
  );
}

function MonthGrid() {
  const weeks = () => {
    const days = calendar().days;
    return Array.from({ length: days.length / 7 }, (_, week) => ({ week, days: days.slice(week * 7, week * 7 + 7) }));
  };
  return (
    <View class="flex-1">
      <View class="flex-row border-b border-border bg-card">
        <Each of={calendar().days.slice(0, 7)} key={(day) => day.weekdayLabel}>
          {(day) => <Text class="flex-1 py-1.5 text-center text-[11px] text-faint">{day().weekdayLabel}</Text>}
        </Each>
      </View>
      <Each of={weeks()} key={(week) => week.week}>
        {(week) => (
          <View class="flex-1 flex-row border-b border-border">
            <Each of={week().days} key={(day) => day.day}>
              {(day) => <MonthDay day={day()} />}
            </Each>
          </View>
        )}
      </Each>
    </View>
  );
}

function MonthDay(props: { day: CalendarDay }) {
  const events = () => [...props.day.allDayEvents, ...props.day.timedEvents];
  const hiddenCount = () => events().length + props.day.todos.length - EVENTS_SHOWN_IN_A_MONTH_DAY;
  return (
    <BaseButton
      onPress={() => changeCalendarView({ kind: "week", day: props.day.day })}
      accessibilityLabel={`${props.day.weekdayLabel} ${props.day.numberLabel}, ${events().length} events`}
      accessibilityHint="Opens its week"
      class={`flex-1 gap-0.5 border-l border-border p-1 first:border-l-0 hover:bg-hover ${props.day.isInMonth ? "" : "bg-sidebar"}`}
    >
      <View class={`h-6 w-6 items-center justify-center rounded-full ${props.day.isToday ? "bg-primary" : ""}`}>
        <Text
          class={`text-[12px] font-medium ${props.day.isToday ? "text-primary-foreground" : props.day.isInMonth ? "text-foreground" : "text-faint"}`}
        >
          {props.day.numberLabel}
        </Text>
      </View>
      <Each of={events().slice(0, EVENTS_SHOWN_IN_A_MONTH_DAY)} key={(event) => event.eventId}>
        {(event) => (
          <View class="flex-row items-center gap-1">
            <View class="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: event().colour }} />
            <Text class="line-clamp-1 flex-1 text-[11px] text-foreground">{event().title}</Text>
          </View>
        )}
      </Each>
      <Each of={props.day.todos.slice(0, Math.max(EVENTS_SHOWN_IN_A_MONTH_DAY - events().length, 0))} key={(todo) => todo.todoId}>
        {(todo) => (
          <View class="flex-row items-center gap-1">
            <View class="h-1.5 w-1.5 rounded-full border" style={{ borderColor: todo().colour }} />
            <Text class="line-clamp-1 flex-1 text-[11px] text-muted-foreground">{todo().title}</Text>
          </View>
        )}
      </Each>
      <If when={hiddenCount() > 0}>
        <Text class="text-[10.5px] text-faint">{`${hiddenCount()} more`}</Text>
      </If>
    </BaseButton>
  );
}
