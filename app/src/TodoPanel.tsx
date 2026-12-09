// One to-do, top to bottom: title, chips (when, list, Block time), notes, steps, a quiet
// line for each thing it is tied to, and once done, an offer to tell the email's sender.
// Every change is saved at once.
import { openUrl, signal, Text, View } from "nsh";
import { Button as BaseButton, Calendar, Input, Popover } from "nsh/base";
import type { SourceEmail } from "./core-types/SourceEmail";
import type { TodoChanges } from "./core-types/TodoChanges";
import type { TodoDetail } from "./core-types/TodoDetail";
import type { TodoStep } from "./core-types/TodoStep";
import { writeEmail } from "./Composer";
import {
  addTodoList,
  addTodoStep,
  blockTime,
  closeTodo,
  draftReplyWithAiApp,
  openLinked,
  perform,
  removeTodoStep,
  saveTodo,
  setTodoStepDone,
  showConversation,
  unlinkIssueFromEmail,
  showEvent,
  todos,
  showNote,
} from "./store";
import { PickedDayAndTime } from "./TimePickers";
import { Button } from "./ui/Button";
import { CALENDAR_CLASSES, CalendarItem } from "./ui/CalendarItem";
import { ChipButton, ChipTrigger } from "./ui/Chip";
import { DoneCheck } from "./ui/DoneCheck";
import { Icon, type IconName } from "./ui/Icon";
import { POPOVER_CLASS, PopoverDivider, PopoverRow } from "./ui/PopoverRow";
import { Avatar } from "./ui/Avatar";
import { headingFont } from "./ui/Layout";

export function TodoPanel(props: { todo: TodoDetail }) {
  const todoId = props.todo.todoId;
  const fields = signal<TodoChanges>({
    title: props.todo.title,
    notes: props.todo.notes,
    dueOn: props.todo.dueOn,
    remindAt: props.todo.remindAt,
    listId: props.todo.listId,
  });
  const change = (changes: Partial<TodoChanges>) => {
    fields.set({ ...fields(), ...changes });
    saveTodo(todoId, fields());
  };
  const todo = () => props.todo;
  const linkedCount = () =>
    [todo().sourceEmail, todo().blockedTime, todo().note, todo().imported].filter((linked) => linked !== null).length;

  return (
    <View class="flex-1 gap-3.5 px-5 pb-5 pt-[18px]">
      <View class="flex-row items-start gap-2.5">
        <View class="pt-1.5">
          <DoneCheck
            isDone={todo().isDone}
            colour={todo().colour}
            label={fields().title}
            size={22}
            onChange={(isDone) => perform({ type: isDone ? "markTodoDone" : "markTodoNotDone", todoId })}
          />
        </View>
        <Input
          defaultValue={fields().title}
          onChange={({ value }) => change({ title: value })}
          multiline
          accessibilityLabel="Title"
          class="flex-1 rounded-md px-1 py-0.5 text-[22px] font-semibold leading-tight text-foreground hover:bg-hover focus:bg-background"
          style={headingFont()}
        />
        <Button label="Close" icon="close" look="quiet" hideLabel onPress={closeTodo} />
      </View>
      <View class="ml-8 flex-row flex-wrap gap-1.5">
        <WhenChip todo={todo()} onChange={change} />
        <ListChip todo={todo()} onChange={(listId) => change({ listId })} />
        <If
          when={todo().blockedTime}
          else={<ChipButton label="Block time" icon="later" look="unset" onPress={() => blockTime(todoId)} hint="Puts an hour for it in the calendar" />}
        >
          {(event) => (
            <ChipButton label={event().label} dotColour={event().colour} look="set" onPress={() => showEvent(event().eventId)} />
          )}
        </If>
      </View>
      <Input
        defaultValue={fields().notes}
        onChange={({ value }) => change({ notes: value })}
        multiline
        placeholder="Add notes"
        accessibilityLabel="Notes"
        class="ml-8 min-h-[44px] rounded-lg px-2 py-1.5 text-sm text-foreground placeholder:text-faint hover:bg-hover focus:bg-background"
      />
      <View class="ml-8">
        <Steps todo={todo()} />
      </View>
      <If when={linkedCount() > 0}>
        <View class="ml-8 gap-1">
          <TodoLinks todo={todo()} />
        </View>
      </If>
      <If when={todo().isDone && !todo().imported ? todo().sourceEmail : null}>
        {(email) => <LetThemKnow email={email()} />}
      </If>
      <View class="flex-1" />
      <View class="flex-row items-center border-t border-border pt-2.5">
        <Text class="flex-1 text-xs text-muted-foreground">{todo().isDone ? "Done" : todo().createdLabel}</Text>
        <Button label="Delete" icon="trash" look="danger" onPress={() => perform({ type: "deleteTodo", todoId })} />
      </View>
    </View>
  );
}

/** One chip for the day and the reminder: "Today · 11:30". */
function WhenChip(props: { todo: TodoDetail; onChange: (changes: Partial<TodoChanges>) => void }) {
  const isOpen = signal(false);
  const choose = (changes: Partial<TodoChanges>) => {
    isOpen.set(false);
    props.onChange(changes);
  };
  const label = () => [props.todo.dueLabel, props.todo.remindLabel].filter(Boolean).join(" · ");
  const look = () =>
    props.todo.isOverdue ? "overdue" : props.todo.dueLabel === "Today" ? "today" : label() ? "set" : "unset";
  return (
    <Popover
      open={isOpen()}
      onOpenChange={({ open }) => isOpen.set(open)}
      align="start"
      offset={6}
      margin={8}
      popupClass={POPOVER_CLASS}
      trigger={<ChipTrigger label={label() || "Add a day"} icon={props.todo.remindAt ? "bell" : "calendar"} look={look()} />}
    >
      <Each of={todos().dayChoices} key={(choice) => choice.day}>
        {(choice) => <PopoverRow name={choice().name} detail={choice().detail} onPress={() => choose({ dueOn: choice().day })} />}
      </Each>
      <Calendar
        value={props.todo.dueOn}
        onChange={({ value }) => typeof value === "string" && choose({ dueOn: value })}
        accessibilityLabel="Pick a day"
        {...CALENDAR_CLASSES}
        renderItem={(entry) => <CalendarItem entry={entry} />}
      />
      <PopoverDivider />
      <Text class="px-2 pb-0.5 pt-1 text-xs font-semibold text-faint">Remind me</Text>
      <Each of={props.todo.remindChoices} key={(choice) => `${choice.name} ${choice.at}`}>
        {(choice) => <PopoverRow name={choice().name} detail={choice().detail} onPress={() => choose({ remindAt: choice().at })} />}
      </Each>
      <PickedDayAndTime timeLabel="Time of the reminder" onChoose={(choice) => choose({ remindAt: choice.until })} />
      <If when={props.todo.dueOn || props.todo.remindAt}>
        <PopoverDivider />
        <PopoverRow name="No date or reminder" detail="" onPress={() => choose({ dueOn: null, remindAt: null })} />
      </If>
    </Popover>
  );
}

/** Where it came from and what it is tied to, a quiet line each: a press opens it. */
function TodoLinks(props: { todo: TodoDetail }) {
  return (
    <>
      <If when={props.todo.note}>
        {(note) => <LinkLine icon="note" kind="From note" title={note().title} onOpen={() => openLinked(() => showNote(note().noteId))} />}
      </If>
      <If when={props.todo.sourceEmail}>
        {(email) => (
          <LinkLine
            icon="mail"
            kind="Mail"
            title={email().senderName}
            detail={`${email().subject} · ${email().timeLabel}`}
            onOpen={() => openLinked(() => showConversation(email().conversationId))}
            onUnlink={props.todo.imported ? () => unlinkIssueFromEmail(props.todo.todoId) : undefined}
          />
        )}
      </If>
      <If when={props.todo.blockedTime}>
        {(event) => <LinkLine icon="calendar" kind="Event" title={event().label} onOpen={() => openLinked(() => showEvent(event().eventId))} />}
      </If>
      <If when={props.todo.imported}>
        {(imported) => (
          <LinkLine
            icon="link"
            kind={imported().serviceName}
            title={imported().label}
            onOpen={() => openUrl(imported().address)}
          />
        )}
      </If>
    </>
  );
}

function LinkLine(props: {
  icon: IconName;
  kind: string;
  title: string;
  detail?: string;
  onOpen: () => void;
  onUnlink?: () => void;
}) {
  return (
    <View class="group flex-row items-center gap-2">
      <Icon name={props.icon} size={13} color="faint" />
      <Text class="text-[12.5px] text-muted-foreground">{props.kind}</Text>
      <BaseButton onPress={props.onOpen} accessibilityLabel={`${props.kind} ${props.title}`} class="min-w-0 shrink flex-row gap-1.5">
        <Text class="text-[12.5px] text-primary">{props.title}</Text>
        <If when={props.detail}>
          <Text class="line-clamp-1 shrink text-[12.5px] text-muted-foreground">{`· ${props.detail}`}</Text>
        </If>
      </BaseButton>
      <If when={props.onUnlink}>
        {(unlink) => (
          <View class="opacity-0 group-hover:opacity-100">
            <Button label="Unlink from this email" icon="close" look="quiet" hideLabel onPress={unlink()} />
          </View>
        )}
      </If>
    </View>
  );
}

/** Once a to-do made from an email is done: reply to say so, or have a reply drafted. */
function LetThemKnow(props: { email: SourceEmail }) {
  const firstName = () => props.email.senderName.split(" ")[0];
  return (
    <View class="ml-8 gap-2.5 rounded-(--radius-card) border border-border bg-background p-3.5">
      <View class="flex-row gap-2.5">
        <Avatar name={props.email.senderName} size={26} />
        <View class="flex-1 gap-0.5">
          <Text class="text-[13.5px] font-medium text-foreground">{`Let ${firstName()} know it's done?`}</Text>
          <Text class="text-[12.5px] text-muted-foreground">{`${props.email.subject} · ${props.email.timeLabel}`}</Text>
        </View>
      </View>
      <View class="ml-9 flex-row gap-1.5">
        <Button
          label="Reply"
          look="primary"
          onPress={() => writeEmail({ type: "reply", messageId: props.email.messageId, toEveryone: false })}
        />
        <Button
          label="Draft reply"
          icon="sparkle"
          hint="Claude Code or Codex writes a draft for you to check"
          onPress={() => {
            showConversation(props.email.conversationId);
            draftReplyWithAiApp(props.email.conversationId);
          }}
        />
      </View>
    </View>
  );
}

function ListChip(props: { todo: TodoDetail; onChange: (listId: string | null) => void }) {
  const isOpen = signal(false);
  const newName = signal("");
  const choose = (listId: string | null) => {
    isOpen.set(false);
    props.onChange(listId);
  };
  const addAndChoose = () => {
    if (!newName().trim()) return;
    const listId = addTodoList(newName(), null);
    newName.set("");
    choose(listId);
  };
  return (
    <Popover
      open={isOpen()}
      onOpenChange={({ open }) => isOpen.set(open)}
      align="start"
      offset={6}
      margin={8}
      popupClass={POPOVER_CLASS}
      trigger={
        <ChipTrigger
          label={props.todo.listName || "No list"}
          icon={props.todo.listId ? undefined : "list"}
          dotColour={props.todo.listId ? props.todo.colour : undefined}
          look={props.todo.listId ? "set" : "unset"}
        />
      }
    >
      <PopoverRow name="No list" detail="" onPress={() => choose(null)} />
      <Each of={todos().lists} key={(list) => list.listId}>
        {(list) => (
          <PopoverRow name={list().name} detail="" dotColour={list().colour} onPress={() => choose(list().listId)} />
        )}
      </Each>
      <Input
        value={newName()}
        onChange={({ value }) => newName.set(value)}
        onSubmit={addAndChoose}
        placeholder="New list"
        accessibilityLabel="New list name"
        class="mt-1 h-8 rounded-(--radius) border border-border bg-background px-2 text-[13px] text-foreground placeholder:text-faint"
      />
    </Popover>
  );
}

function Steps(props: { todo: TodoDetail }) {
  const newStep = signal("");
  const add = () => {
    if (!newStep().trim()) return;
    addTodoStep(props.todo.todoId, newStep());
    newStep.set("");
  };
  return (
    <View class="gap-1">
      <If when={props.todo.steps.length > 0}>
        <View class="flex-row items-center justify-between px-0.5">
          <Text class="text-xs font-semibold text-faint">Steps</Text>
          <Text class="text-xs text-faint">{`${props.todo.stepsDone}/${props.todo.steps.length}`}</Text>
        </View>
      </If>
      <Each of={props.todo.steps} key={(step) => step.stepId}>
        {(step) => <StepRow step={step()} colour={props.todo.colour} />}
      </Each>
      <View class="h-8 flex-row items-center gap-2.5 px-0.5">
        <Icon name="add" size={15} color="faint" />
        <Input
          value={newStep()}
          onChange={({ value }) => newStep.set(value)}
          onSubmit={add}
          placeholder="Add a step"
          accessibilityLabel="Add a step"
          class="h-8 flex-1 text-[13.5px] text-foreground placeholder:text-faint"
        />
      </View>
    </View>
  );
}

function StepRow(props: { step: TodoStep; colour: string }) {
  return (
    <View class="group h-8 flex-row items-center gap-2.5 rounded-md px-0.5 hover:bg-hover">
      <DoneCheck
        isDone={props.step.isDone}
        colour={props.colour}
        label={props.step.title}
        size={15}
        onChange={(isDone) => setTodoStepDone(props.step.stepId, isDone)}
      />
      <Text class={`flex-1 text-[13.5px] ${props.step.isDone ? "text-faint line-through" : "text-foreground"}`}>
        {props.step.title}
      </Text>
      <BaseButton
        onPress={() => removeTodoStep(props.step.stepId)}
        accessibilityLabel={`Remove the step ${props.step.title}`}
        class="h-6 w-6 items-center justify-center rounded-md opacity-0 group-hover:opacity-100 focus-visible:opacity-100"
      >
        <Icon name="close" size={12} color="faint" />
      </BaseButton>
    </View>
  );
}

