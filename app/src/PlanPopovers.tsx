// Making a to-do, an event or a reminder from the open email. Each starts with
// the email's subject and stays linked to it: replying ticks them off.
import { signal, Text, View } from "nsh";
import { Calendar, Input, Popover, TimeField } from "nsh/base";
import { typedChoice } from "./LaterPopover";
import { addEvent, addReminder, addTodo, laterChoices, todos } from "./store";
import { Button, PopupTrigger } from "./ui/Button";
import { CALENDAR_CLASSES, CalendarItem } from "./ui/CalendarItem";
import { POPOVER_CLASS, PopoverDivider, PopoverRow } from "./ui/PopoverRow";

const TITLE_INPUT_CLASS =
  "mb-1 h-8 rounded-(--radius) border border-border bg-background px-2 text-[13px] text-foreground placeholder:text-faint";

export function TodoFromEmailPopover(props: { messageId: string; subject: string }) {
  const isOpen = signal(false);
  const title = signal(props.subject);
  const add = (dueOn: string | null) => {
    addTodo({ typed: title(), listId: null, fromMessageId: props.messageId, dueOn });
    isOpen.set(false);
  };
  return (
    <Popover
      open={isOpen()}
      onOpenChange={({ open }) => {
        isOpen.set(open);
        title.set(props.subject);
      }}
      align="start"
      offset={6}
      margin={8}
      popupClass={POPOVER_CLASS}
      trigger={<PopupTrigger label="Make a to-do" icon="todo" hideLabel look="quiet" isOpen={isOpen()} />}
    >
      <Input
        value={title()}
        onChange={({ value }) => title.set(value)}
        onSubmit={() => add(null)}
        autoFocus
        accessibilityLabel="To-do title"
        class={TITLE_INPUT_CLASS}
      />
      <Each of={todos().dayChoices} key={(choice) => choice.day}>
        {(choice) => <PopoverRow name={choice().name} detail={choice().detail} onPress={() => add(choice().day)} />}
      </Each>
      <PopoverDivider />
      <PopoverRow name="No date" detail="" onPress={() => add(null)} />
    </Popover>
  );
}

export function EventFromEmailPopover(props: { messageId: string; subject: string }) {
  const isOpen = signal(false);
  const title = signal(props.subject);
  const pickedDay = signal<string | null>(null);
  const pickedTime = signal("09:00");
  const add = () => {
    const day = pickedDay();
    if (!day) return;
    isOpen.set(false);
    addEvent({ title: title(), day, starts: pickedTime(), fromMessageId: props.messageId });
  };
  return (
    <Popover
      open={isOpen()}
      onOpenChange={({ open }) => {
        isOpen.set(open);
        title.set(props.subject);
        pickedDay.set(null);
      }}
      align="start"
      offset={6}
      margin={8}
      popupClass={POPOVER_CLASS}
      trigger={<PopupTrigger label="Add to the calendar" icon="calendar" hideLabel look="quiet" isOpen={isOpen()} />}
    >
      <Input
        value={title()}
        onChange={({ value }) => title.set(value)}
        autoFocus
        accessibilityLabel="Event title"
        class={TITLE_INPUT_CLASS}
      />
      <Calendar
        value={pickedDay()}
        onChange={({ value }) => pickedDay.set(typeof value === "string" ? value : null)}
        accessibilityLabel="Pick a day"
        {...CALENDAR_CLASSES}
        renderItem={(entry) => <CalendarItem entry={entry} />}
      />
      <View class="flex-row items-center gap-2 px-1 pt-1">
        <Text class="text-[13px] text-muted-foreground">At</Text>
        <TimeField
          value={pickedTime()}
          onChange={({ value }) => pickedTime.set(value)}
          accessibilityLabel="Starts at"
          class="h-7 flex-row items-center rounded-(--radius) border border-border bg-background px-2"
          segmentClass="rounded px-0.5 text-[13px] text-foreground focus:bg-selected"
          separatorClass="text-[13px] text-faint"
        />
        <View class="flex-1" />
        <If when={pickedDay()}>
          <Button label="Add event" look="confirm" onPress={add} />
        </If>
      </View>
    </Popover>
  );
}

export function ReminderFromEmailPopover(props: { messageId: string; subject: string }) {
  const isOpen = signal(false);
  const typed = signal("");
  const remind = (at: number) => {
    addReminder(props.subject, at, props.messageId);
    isOpen.set(false);
  };
  return (
    <Popover
      open={isOpen()}
      onOpenChange={({ open }) => {
        isOpen.set(open);
        typed.set("");
      }}
      align="start"
      offset={6}
      margin={8}
      popupClass={POPOVER_CLASS}
      trigger={<PopupTrigger label="Remind me" icon="bell" hideLabel look="quiet" isOpen={isOpen()} />}
    >
      <Input
        value={typed()}
        onChange={({ value }) => typed.set(value)}
        onSubmit={() => {
          const choice = typedChoice(typed());
          if (choice) remind(choice.until);
        }}
        autoFocus
        placeholder="Type a time: fri 9am, in 2 hours"
        accessibilityLabel="Type when to remind you"
        class={TITLE_INPUT_CLASS}
      />
      <Each of={laterChoices(typed())} key={(choice) => `${choice.name} ${choice.until}`}>
        {(choice) => <PopoverRow name={choice().name} detail={choice().timeLabel} onPress={() => remind(choice().until)} />}
      </Each>
    </Popover>
  );
}
