// One event, laid out like a to-do: title, chips (day, time, calendar, alert),
// place, notes, its to-do and the email it came from. Every change is saved at
// once. Read-only calendars and repeating events are only shown.
import { signal, Text, View } from "nsh";
import { Calendar, Checkbox, Input, Popover, TimeField } from "nsh/base";
import type { EventChanges } from "./core-types/EventChanges";
import type { EventDetail } from "./core-types/EventDetail";
import { closeEvent, perform, saveEvent, showTodo } from "./store";
import { Button } from "./ui/Button";
import { CALENDAR_CLASSES, CalendarItem } from "./ui/CalendarItem";
import { ChipButton, ChipTrigger } from "./ui/Chip";
import { Icon } from "./ui/Icon";
import { POPOVER_CLASS, PopoverDivider, PopoverRow } from "./ui/PopoverRow";
import { SourceEmailCard } from "./ui/SourceEmailCard";

const ALERT_CHOICES: { minutes: number | null; name: string }[] = [
  { minutes: null, name: "No alert" },
  { minutes: 0, name: "At the start" },
  { minutes: 5, name: "5 minutes before" },
  { minutes: 10, name: "10 minutes before" },
  { minutes: 15, name: "15 minutes before" },
  { minutes: 30, name: "30 minutes before" },
  { minutes: 60, name: "1 hour before" },
  { minutes: 24 * 60, name: "1 day before" },
];

const TIME_FIELD_CLASSES = {
  class: "h-7 flex-row items-center rounded-full border border-border bg-card px-2.5",
  segmentClass: "rounded px-0.5 text-[12.5px] font-medium text-foreground focus:bg-selected",
  separatorClass: "text-[12.5px] text-faint",
};

export function EventPanel(props: { event: EventDetail }) {
  const eventId = props.event.eventId;
  const fields = signal<EventChanges>({
    calendarId: props.event.calendarId,
    title: props.event.title,
    day: props.event.day,
    starts: props.event.starts,
    ends: props.event.ends,
    isAllDay: props.event.isAllDay,
    location: props.event.location,
    notes: props.event.notes,
    alertMinutesBefore: props.event.alertMinutesBefore,
  });
  const change = (changes: Partial<EventChanges>) => {
    fields.set({ ...fields(), ...changes });
    saveEvent(eventId, fields());
  };
  const event = () => props.event;

  return (
    <View class="flex-1">
      <View class="h-11 flex-row items-center gap-1 border-b border-border px-3">
        <View class="h-2 w-2 rounded-full" style={{ backgroundColor: event().colour }} />
        <Text class="flex-1 text-xs text-faint">{event().calendarName}</Text>
        <If when={event().canBeChanged}>
          <Button label="Delete" icon="trash" look="quiet" hideLabel onPress={() => perform({ type: "deleteEvent", eventId })} />
        </If>
        <Button label="Close" icon="close" look="quiet" hideLabel onPress={closeEvent} />
      </View>
      <View class="flex-1 gap-4 p-5">
        <If when={event().canBeChanged} else={<ReadOnlyEvent event={event()} />}>
          <Input
            defaultValue={fields().title}
            onChange={({ value }) => change({ title: value })}
            multiline
            autoFocus={fields().title === "New event"}
            accessibilityLabel="Title"
            class="text-[17px] font-semibold text-foreground"
          />
          <View class="flex-row flex-wrap items-center gap-1.5">
            <DayChip event={event()} onChange={(day) => change({ day })} />
            <If when={!fields().isAllDay}>
              <TimeField
                value={fields().starts}
                onChange={({ value }) => change({ starts: value })}
                accessibilityLabel="Starts at"
                {...TIME_FIELD_CLASSES}
              />
              <Text class="text-[12.5px] text-faint">to</Text>
              <TimeField
                value={fields().ends}
                onChange={({ value }) => change({ ends: value })}
                accessibilityLabel="Ends at"
                {...TIME_FIELD_CLASSES}
              />
            </If>
            <Checkbox
              checked={fields().isAllDay}
              onChange={({ checked }) => change({ isAllDay: checked })}
              accessibilityLabel="All day"
              class="h-7 flex-row items-center gap-1.5 px-1"
              indicatorClass="h-3.5 w-3.5 items-center justify-center rounded-[4px] border-[1.5px] border-border"
              indicator={fields().isAllDay ? <Icon name="done" size={11} color="foreground" /> : undefined}
            >
              <Text class="text-[12.5px] text-muted-foreground">All day</Text>
            </Checkbox>
          </View>
          <View class="flex-row flex-wrap gap-1.5">
            <CalendarChip event={event()} onChange={(calendarId) => change({ calendarId })} />
            <AlertChip minutes={fields().alertMinutesBefore} onChange={(alertMinutesBefore) => change({ alertMinutesBefore })} />
          </View>
          <View class="h-8 flex-row items-center gap-2 rounded-lg border border-border bg-background px-2.5">
            <Icon name="place" size={14} color="faint" />
            <Input
              defaultValue={fields().location}
              onChange={({ value }) => change({ location: value })}
              placeholder="Place or video link"
              accessibilityLabel="Place"
              class="h-7 flex-1 text-[13.5px] text-foreground placeholder:text-faint"
            />
          </View>
          <Input
            defaultValue={fields().notes}
            onChange={({ value }) => change({ notes: value })}
            multiline
            placeholder="Notes"
            accessibilityLabel="Notes"
            class="min-h-[60px] rounded-lg border border-border bg-background p-2.5 text-[13.5px] text-foreground placeholder:text-faint"
          />
        </If>
        <If when={event().todo}>
          {(todo) => (
            <View class="gap-2">
              <Text class="text-xs font-semibold text-faint">Time for the to-do</Text>
              <ChipButton
                label={todo().title}
                icon="todo"
                look={todo().isDone ? "unset" : "set"}
                onPress={() => showTodo(todo().todoId)}
              />
            </View>
          )}
        </If>
        <If when={event().sourceEmail}>
          {(email) => (
            <View class="gap-2">
              <Text class="text-xs font-semibold text-faint">From email</Text>
              <SourceEmailCard email={email()} />
            </View>
          )}
        </If>
      </View>
    </View>
  );
}

function ReadOnlyEvent(props: { event: EventDetail }) {
  const timeLabel = () => (props.event.isAllDay ? "All day" : `${props.event.starts}–${props.event.ends}`);
  return (
    <View class="gap-3">
      <Text class="text-[17px] font-semibold text-foreground">{props.event.title}</Text>
      <Text class="text-[13.5px] text-foreground">{`${props.event.dayLabel}, ${timeLabel()}`}</Text>
      <If when={props.event.repeatLabel}>
        <View class="flex-row items-center gap-1.5">
          <Icon name="repeat" size={14} color="faint" />
          <Text class="text-[13px] text-muted-foreground">{props.event.repeatLabel}</Text>
        </View>
      </If>
      <If when={props.event.location}>
        <View class="flex-row items-center gap-1.5">
          <Icon name="place" size={14} color="faint" />
          <Text class="text-[13px] text-foreground">{props.event.location}</Text>
        </View>
      </If>
      <If when={props.event.notes}>
        <Text class="text-[13px] text-foreground">{props.event.notes}</Text>
      </If>
      <Text class="text-xs text-faint">
        {props.event.repeatLabel
          ? "Repeating events are changed in the calendar app they come from."
          : "This calendar can only be read."}
      </Text>
    </View>
  );
}

function DayChip(props: { event: EventDetail; onChange: (day: string) => void }) {
  const isOpen = signal(false);
  return (
    <Popover
      open={isOpen()}
      onOpenChange={({ open }) => isOpen.set(open)}
      align="start"
      offset={6}
      margin={8}
      popupClass={POPOVER_CLASS}
      trigger={<ChipTrigger label={props.event.dayLabel} icon="calendar" look="set" />}
    >
      <Calendar
        value={props.event.day}
        onChange={({ value }) => {
          if (typeof value !== "string") return;
          isOpen.set(false);
          props.onChange(value);
        }}
        accessibilityLabel="Pick a day"
        {...CALENDAR_CLASSES}
        renderItem={(entry) => <CalendarItem entry={entry} />}
      />
    </Popover>
  );
}

function CalendarChip(props: { event: EventDetail; onChange: (calendarId: string) => void }) {
  const isOpen = signal(false);
  return (
    <Popover
      open={isOpen()}
      onOpenChange={({ open }) => isOpen.set(open)}
      align="start"
      offset={6}
      margin={8}
      popupClass={POPOVER_CLASS}
      trigger={<ChipTrigger label={props.event.calendarName} dotColour={props.event.colour} look="set" />}
    >
      <Each of={props.event.calendars.filter((choice) => !choice.isReadOnly)} key={(choice) => choice.calendarId}>
        {(choice) => (
          <PopoverRow
            name={choice().name}
            detail={choice().detail}
            dotColour={choice().colour}
            onPress={() => {
              isOpen.set(false);
              props.onChange(choice().calendarId);
            }}
          />
        )}
      </Each>
    </Popover>
  );
}

function AlertChip(props: { minutes: number | null; onChange: (minutes: number | null) => void }) {
  const isOpen = signal(false);
  const label = () => ALERT_CHOICES.find((choice) => choice.minutes === props.minutes)?.name ?? `${props.minutes} minutes before`;
  return (
    <Popover
      open={isOpen()}
      onOpenChange={({ open }) => isOpen.set(open)}
      align="start"
      offset={6}
      margin={8}
      popupClass={POPOVER_CLASS}
      trigger={<ChipTrigger label={props.minutes === null ? "Add an alert" : label()} icon="bell" look={props.minutes === null ? "unset" : "set"} />}
    >
      <Each of={ALERT_CHOICES} key={(choice) => String(choice.minutes)}>
        {(choice) => (
          <>
            <If when={choice().minutes === 0}>
              <PopoverDivider />
            </If>
            <PopoverRow
              name={choice().name}
              detail=""
              onPress={() => {
                isOpen.set(false);
                props.onChange(choice().minutes);
              }}
            />
          </>
        )}
      </Each>
    </Popover>
  );
}
