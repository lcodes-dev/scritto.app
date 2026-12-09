// Calendar: a week of hours or a month of days, with the calendars, a small
// month on the left and the picked event on the right.
import { Scroll, signal, Text, View } from "nsh";
import { Button as BaseButton, Checkbox, Menu, MenuItem } from "nsh/base";
import { AddCalendarDialog } from "../AddCalendarDialog";
import type { CalendarChoice } from "../core-types/CalendarChoice";
import type { CalendarDay } from "../core-types/CalendarDay";
import type { ShownEvent } from "../core-types/ShownEvent";
import { EventPanel } from "../EventPanel";
import {
  addEvent,
  calendar,
  calendarView,
  changeCalendarView,
  goToPage,
  showCalendar,
  showEvent,
  showTodo,
  shownEvent,
  switchCalendarSetting,
} from "../store";
import { Button, PopupTrigger } from "../ui/Button";
import { Icon } from "../ui/Icon";
import { PageHeader } from "../ui/Layout";
import { MENU_POPUP_CLASS } from "../ui/TextMenuItem";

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
        <ViewMenu />
        <Button
          label="Event"
          icon="add"
          look="primary"
          onPress={() => addEvent({ title: "New event", day: calendarView().day || calendar().today, starts: "09:00", fromMessageId: null })}
        />
      </PageHeader>
      <View class="flex-1 flex-row">
        <Scroll class="w-[248px] border-r border-border bg-page max-[900px]:hidden">
          <View class="gap-1 p-3">
            <SmallMonth />
            <View class="flex-row items-center pr-1">
              <RailLabel text="Calendars" />
              <View class="flex-1" />
              <Button label="Add a calendar" shortLabel="Add" icon="add" onPress={() => isAddingCalendar.set(true)} />
            </View>
            <Each of={calendar().calendars} key={(choice) => choice.calendarId}>
              {(choice) => <CalendarToggle choice={choice()} />}
            </Each>
            <Each of={calendar().calendarAccounts.filter((account) => account.syncProblem)} key={(account) => account.calendarAccountId}>
              {(account) => <Text class="px-1 text-[11.5px] text-destructive">{`${account().userName}: ${account().syncProblem}`}</Text>}
            </Each>
          </View>
        </Scroll>
        <View class="flex-1 bg-card">
          <If when={isWeek()} else={<MonthGrid />}>
            <WeekGrid />
          </If>
          <If when={shownEvent()}>
            <View class="absolute bottom-2.5 right-2.5 top-2.5 w-[360px] max-w-[94%] rounded-(--radius-card) border border-border bg-card shadow-xl">
              {/* Keyed by the event, so its fields start over when another one is picked. */}
              <Each of={[shownEvent()!]} key={(event) => event.eventId}>
                {(event) => <EventPanel event={event()} />}
              </Each>
            </View>
          </If>
        </View>
      </View>
      <AddCalendarDialog isOpen={isAddingCalendar()} onClose={() => isAddingCalendar.set(false)} />
    </View>
  );
}

const todosLabel = (count: number) => (count === 1 ? "1 to-do" : `${count} to-dos`);

/** What else the calendar shows besides events. */
function ViewMenu() {
  return (
    <Menu
      popupClass={`${MENU_POPUP_CLASS} min-w-[220px]`}
      offset={4}
      align="end"
      trigger={<PopupTrigger label="View" icon="chevronDown" />}
    >
      <ViewMenuItem label="To-dos with a date" setting="calendar_todos" isOn={calendar().showsTodos} />
      <ViewMenuItem label="Reminders" setting="calendar_reminders" isOn={calendar().showsReminders} />
    </Menu>
  );
}

function ViewMenuItem(props: { label: string; setting: string; isOn: boolean }) {
  return (
    <MenuItem
      onSelect={() => switchCalendarSetting(props.setting, !props.isOn)}
      class="h-8 flex-row items-center gap-2 rounded-md px-2 hover:bg-hover focus:bg-hover"
    >
      <View class="w-4">
        <If when={props.isOn}>
          <Icon name="done" size={14} color="foreground" />
        </If>
      </View>
      <Text class="text-[13px] text-foreground">{props.label}</Text>
    </MenuItem>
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

function RailLabel(props: { text: string }) {
  return (
    <Text role="header" class="px-1 pb-1 pt-4 text-xs font-semibold text-faint">
      {props.text}
    </Text>
  );
}

const WEEKDAY_LETTERS = ["M", "T", "W", "T", "F", "S", "S"];

function SmallMonth() {
  const month = () => calendar().miniMonth;
  return (
    <View class="gap-1">
      <Text class="px-1 text-[13px] font-semibold text-foreground">{month().title}</Text>
      <View class="flex-row flex-wrap">
        <Each of={WEEKDAY_LETTERS.map((letter, index) => ({ letter, index }))} key={(entry) => entry.index}>
          {(entry) => <Text class="w-[14.28%] text-center text-[11px] text-faint">{entry().letter}</Text>}
        </Each>
        <Each of={Array.from({ length: month().leadingBlanks }, (_, index) => index)} key={(index) => index}>
          {() => <View class="h-7 w-[14.28%]" />}
        </Each>
        <Each of={month().days} key={(day) => day.day}>
          {(day) => (
            <BaseButton
              onPress={() => changeCalendarView({ ...calendarView(), day: day().day })}
              accessibilityLabel={day().day}
              class={`h-7 w-[14.28%] items-center justify-center rounded-md hover:bg-hover ${day().isInView ? "bg-selected" : ""}`}
            >
              <Text
                class={`text-[11.5px] ${day().isToday ? "font-bold text-primary" : "text-foreground"}`}
              >
                {day().numberLabel}
              </Text>
              <View class={`h-1 w-1 rounded-full ${day().hasEvents ? "bg-faint" : ""}`} />
            </BaseButton>
          )}
        </Each>
      </View>
    </View>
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
        <Text class="line-clamp-1 text-[10.5px] text-muted-foreground">
          {event().location ? `${event().timeLabel} · ${event().location}` : event().timeLabel}
        </Text>
      </If>
    </BaseButton>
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
