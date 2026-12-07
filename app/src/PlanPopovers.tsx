// + Add on an email: a to-do, an event, a reminder or a note, each starting
// with the email's subject and linked to it, or an imported issue to link.
// Replying ticks the to-dos off; an issue is done when its own app closes it.
import { signal, Text, View } from "nsh";
import { Calendar, Input, Popover, TimeField } from "nsh/base";
import type { LinkedItem } from "./core-types/LinkedItem";
import { addEvent, addTodo, addTodoWithTime, linkIssueToEmail, todos } from "./store";
import { TypedTimeChoices } from "./TimePickers";
import { Button, PopupTrigger } from "./ui/Button";
import { CALENDAR_CLASSES, CalendarItem } from "./ui/CalendarItem";
import { POPOVER_CLASS, PopoverDivider, PopoverRow } from "./ui/PopoverRow";

const TITLE_INPUT_CLASS =
  "mb-1 h-8 rounded-(--radius) border border-border bg-background px-2 text-[13px] text-foreground placeholder:text-faint";

type Making = "choice" | "todo" | "event" | "reminder" | "issue";

export function AddFromEmailPopover(props: {
  messageId: string;
  subject: string;
  onNote: () => void;
  /** Open issues imported from GitHub, Jira, Linear or Todoist, not linked to this email yet. */
  issuesToLink: LinkedItem[];
  /** The trigger's words: "Add" in the toolbar, "Add or link" under the Linked panel. */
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
        <If when={props.issuesToLink.length > 0}>
          <PopoverDivider />
          <PopoverRow name="Link an issue" detail="from your connections" onPress={() => making.set("issue")} />
        </If>
      </If>
      <If when={making() === "issue"}>
        <IssuePicker
          issues={props.issuesToLink}
          onPick={(todoId) => {
            linkIssueToEmail(todoId, props.messageId);
            close();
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

function IssuePicker(props: { issues: LinkedItem[]; onPick: (todoId: string) => void }) {
  const typed = signal("");
  const matching = () => {
    const words = typed().trim().toLowerCase();
    return props.issues.filter((issue) => `${issue.title} ${issue.detail}`.toLowerCase().includes(words)).slice(0, 8);
  };
  return (
    <>
      <Input
        value={typed()}
        onChange={({ value }) => typed.set(value)}
        onSubmit={() => {
          const first = matching()[0];
          if (first) props.onPick(first.id);
        }}
        autoFocus
        placeholder="Find an issue"
        accessibilityLabel="Find an issue"
        class={TITLE_INPUT_CLASS}
      />
      <Each of={matching()} key={(issue) => issue.id}>
        {(issue) => <PopoverRow name={issue().title} detail={issue().detail} onPress={() => props.onPick(issue().id)} />}
      </Each>
      <If when={matching().length === 0}>
        <Text class="px-2 py-1.5 text-[13px] text-muted-foreground">No open issue matches</Text>
      </If>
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
