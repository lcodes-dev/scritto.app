// One to-do, top to bottom: title, chips (day, reminder, list, Block time),
// notes, steps and the email it came from. Every change is saved at once.
import { openUrl, signal, Text, View } from "nsh";
import { Button as BaseButton, Calendar, Input, Popover } from "nsh/base";
import type { TodoChanges } from "./core-types/TodoChanges";
import type { TodoDetail } from "./core-types/TodoDetail";
import type { TodoStep } from "./core-types/TodoStep";
import { writeEmail } from "./Composer";
import {
  addTodoList,
  addTodoStep,
  blockTime,
  closeTodo,
  perform,
  removeTodoStep,
  saveTodo,
  setTodoStepDone,
  showConversation,
  showEvent,
  todos,
  showNote,
} from "./store";
import { PickedDayAndTime } from "./TimePickers";
import { Button } from "./ui/Button";
import { CALENDAR_CLASSES, CalendarItem } from "./ui/CalendarItem";
import { ChipButton, ChipTrigger } from "./ui/Chip";
import { DoneCheck } from "./ui/DoneCheck";
import { Icon } from "./ui/Icon";
import { POPOVER_CLASS, PopoverDivider, PopoverRow } from "./ui/PopoverRow";
import { SourceEmailCard } from "./ui/SourceEmailCard";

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
          class="flex-1 rounded-md px-1 py-0.5 text-lg font-semibold text-foreground hover:bg-hover focus:bg-background"
        />
        <Button label="Close" icon="close" look="quiet" hideLabel onPress={closeTodo} />
      </View>
      <View class="ml-8 flex-row flex-wrap gap-1.5">
        <DueChip todo={todo()} onChange={(dueOn) => change({ dueOn })} />
        <RemindChip todo={todo()} onChange={(remindAt) => change({ remindAt })} />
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
      <If when={todo().sourceEmail}>
        {(email) => (
          <View class="ml-8 gap-1.5">
            <SourceEmailCard email={email()} />
            <View class="flex-row items-center gap-1.5">
              <Button label="Open email" onPress={() => showConversation(email().conversationId)} />
              <Button
                label="Reply"
                icon="reply"
                onPress={() => writeEmail({ type: "reply", messageId: email().messageId, toEveryone: false })}
              />
              <Text class="text-xs text-faint">Replying ticks this off.</Text>
            </View>
          </View>
        )}
      </If>
      <If when={todo().note}>
        {(note) => (
          <View class="ml-8 flex-row">
            <Button label={`Note · ${note().title}`} icon="note" onPress={() => showNote(note().noteId)} />
          </View>
        )}
      </If>
      <If when={todo().imported}>
        {(imported) => (
          <View class="ml-8 flex-row">
            <Button
              label={`Open ${imported().label} in ${imported().serviceName}`}
              icon="arrow"
              onPress={() => openUrl(imported().address)}
            />
          </View>
        )}
      </If>
      <View class="flex-1" />
      <View class="flex-row items-center border-t border-border pt-2.5">
        <Text class="flex-1 text-xs text-muted-foreground">{todo().isDone ? "Done" : todo().createdLabel}</Text>
        <Button label="Delete" icon="trash" look="danger" onPress={() => perform({ type: "deleteTodo", todoId })} />
      </View>
    </View>
  );
}

function DueChip(props: { todo: TodoDetail; onChange: (dueOn: string | null) => void }) {
  const isOpen = signal(false);
  const choose = (dueOn: string | null) => {
    isOpen.set(false);
    props.onChange(dueOn);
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
          label={props.todo.dueLabel || "Add a day"}
          icon="calendar"
          look={props.todo.isOverdue ? "overdue" : props.todo.dueLabel === "Today" ? "today" : props.todo.dueOn ? "set" : "unset"}
        />
      }
    >
      <Each of={todos().dayChoices} key={(choice) => choice.day}>
        {(choice) => <PopoverRow name={choice().name} detail={choice().detail} onPress={() => choose(choice().day)} />}
      </Each>
      <PopoverDivider />
      <Calendar
        value={props.todo.dueOn}
        onChange={({ value }) => typeof value === "string" && choose(value)}
        accessibilityLabel="Pick a day"
        {...CALENDAR_CLASSES}
        renderItem={(entry) => <CalendarItem entry={entry} />}
      />
      <If when={props.todo.dueOn}>
        <PopoverDivider />
        <PopoverRow name="No date" detail="" onPress={() => choose(null)} />
      </If>
    </Popover>
  );
}

function RemindChip(props: { todo: TodoDetail; onChange: (remindAt: number | null) => void }) {
  const isOpen = signal(false);
  const choose = (remindAt: number | null) => {
    isOpen.set(false);
    props.onChange(remindAt);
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
          label={props.todo.remindLabel || "Remind me"}
          icon="bell"
          look={props.todo.remindAt ? "set" : "unset"}
        />
      }
    >
      <Each of={props.todo.remindChoices} key={(choice) => `${choice.name} ${choice.at}`}>
        {(choice) => <PopoverRow name={choice().name} detail={choice().detail} onPress={() => choose(choice().at)} />}
      </Each>
      <PopoverDivider />
      <PickedDayAndTime timeLabel="Time of the reminder" onChoose={(choice) => choose(choice.until)} />
      <If when={props.todo.remindAt}>
        <PopoverDivider />
        <PopoverRow name="No reminder" detail="" onPress={() => choose(null)} />
      </If>
    </Popover>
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

