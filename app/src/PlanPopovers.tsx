// + Add on an email: a to-do, an event, a reminder or a note, each starting
// with the email's subject and linked to it. Replying ticks the to-dos off.
import { signal, Text, View } from "nsh";
import { Calendar, Input, Popover, TimeField } from "nsh/base";
import { addEvent, addTodo, addTodoWithTime, todos } from "./store";
import { TypedTimeChoices } from "./TimePickers";
import { Button, PopupTrigger } from "./ui/Button";
import { CALENDAR_CLASSES, CalendarItem } from "./ui/CalendarItem";
import { POPOVER_CLASS, PopoverDivider, PopoverRow } from "./ui/PopoverRow";

const TITLE_INPUT_CLASS =
  "mb-1 h-8 rounded-(--radius) border border-border bg-background px-2 text-[13px] text-foreground placeholder:text-faint";

type Making = "choice" | "todo" | "event" | "reminder";

export function AddFromEmailPopover(props: {
  messageId: string;
  subject: string;
  onNote: () => void;
  /** The trigger's words: "Add" in the toolbar, "Add to-do, event or note" under the Linked panel. */
  label: string;
}) {
  const making = signal<Making>("choice");
  const isOpen = signal(false);
  const close = () => isOpen.set(false);
  return (
    <Popover
      open={isOpen()}
      onOpenChange={({ open }) => {
        isOpen.set(open);
        making.set("choice");
      }}
      align="start"
      offset={6}
      margin={8}
      popupClass={POPOVER_CLASS}
      trigger={<PopupTrigger label={props.label} icon="add" look="quiet" isOpen={isOpen()} />}
    >
      <If when={making() === "choice"}>
        <PopoverRow name="To-do" detail="with a day" onPress={() => making.set("todo")} />
        <PopoverRow name="Event" detail="in the calendar" onPress={() => making.set("event")} />
        <PopoverRow name="Reminder" detail="at a time" onPress={() => making.set("reminder")} />
        <PopoverRow
          name="Note"
          detail="quotes what you selected"
          onPress={() => {
            close();
            props.onNote();
          }}
        />
      </If>
      <If when={making() === "todo"}>
        <TodoForm messageId={props.messageId} subject={props.subject} onDone={close} />
      </If>
      <If when={making() === "event"}>
        <EventForm messageId={props.messageId} subject={props.subject} onDone={close} />
      </If>
      <If when={making() === "reminder"}>
        <TypedTimeChoices
          label="Type when to remind you"
          onChoose={(choice) => {
            addTodoWithTime(props.subject, choice.until, props.messageId);
            close();
          }}
        />
      </If>
    </Popover>
  );
}

function TodoForm(props: { messageId: string; subject: string; onDone: () => void }) {
  const title = signal(props.subject);
  const add = (dueOn: string | null) => {
    addTodo({ typed: title(), listId: null, fromMessageId: props.messageId, dueOn });
    props.onDone();
  };
  return (
    <>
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
    </>
  );
}

function EventForm(props: { messageId: string; subject: string; onDone: () => void }) {
  const title = signal(props.subject);
  const pickedDay = signal<string | null>(null);
  const pickedTime = signal("09:00");
  const add = () => {
    const day = pickedDay();
    if (!day) return;
    props.onDone();
    addEvent({ title: title(), day, starts: pickedTime(), fromMessageId: props.messageId });
  };
  return (
    <>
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
    </>
  );
}
