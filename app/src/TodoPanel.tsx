// One to-do, top to bottom: title, chips (day, reminder, list, Block time),
// notes, steps and the email it came from. Every change is saved at once.
import { signal, Text, View } from "nsh";
import { Button as BaseButton, Calendar, Input, Popover, TimeField } from "nsh/base";
import type { TodoChanges } from "./core-types/TodoChanges";
import type { TodoDetail } from "./core-types/TodoDetail";
import type { TodoStep } from "./core-types/TodoStep";
import { writeEmail } from "./Composer";
import { typedChoice } from "./LaterPopover";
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
} from "./store";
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
    <View class="flex-1">
      <View class="h-11 flex-row items-center gap-1 border-b border-border px-3">
        <Text class="flex-1 text-xs text-faint">{todo().createdLabel}</Text>
        <Button
          label="Delete"
          icon="trash"
          look="quiet"
          hideLabel
          onPress={() => perform({ type: "deleteTodo", todoId })}
        />
        <Button label="Close" icon="close" look="quiet" hideLabel onPress={closeTodo} />
      </View>
      <View class="flex-1 gap-4 p-5">
        <View class="flex-row items-start gap-3">
          <View class="pt-1">
            <DoneCheck
              isDone={todo().isDone}
              colour={todo().colour}
              label={fields().title}
              size={20}
              onChange={(isDone) => perform({ type: isDone ? "markTodoDone" : "markTodoNotDone", todoId })}
            />
          </View>
          <Input
            defaultValue={fields().title}
            onChange={({ value }) => change({ title: value })}
            multiline
            accessibilityLabel="Title"
            class="flex-1 text-[17px] font-semibold text-foreground"
          />
        </View>
        <View class="flex-row flex-wrap gap-1.5">
          <DueChip todo={todo()} onChange={(dueOn) => change({ dueOn })} />
          <RemindChip todo={todo()} onChange={(remindAt) => change({ remindAt })} />
          <ListChip todo={todo()} onChange={(listId) => change({ listId })} />
          <If
            when={todo().blockedTime}
            else={<ChipButton label="Block time" icon="calendar" look="unset" onPress={() => blockTime(todoId)} hint="Puts an hour for it in the calendar" />}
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
          placeholder="Notes"
          accessibilityLabel="Notes"
          class="min-h-[60px] rounded-lg border border-border bg-background p-2.5 text-[13.5px] text-foreground placeholder:text-faint"
        />
        <Steps todo={todo()} />
        <If when={todo().sourceEmail}>
          {(email) => (
            <View class="gap-2">
              <Text class="text-xs font-semibold text-faint">From email</Text>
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
          look={props.todo.isOverdue ? "overdue" : props.todo.dueOn ? "set" : "unset"}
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
  const pickedDay = signal<string | null>(null);
  const pickedTime = signal("09:00");
  const pickedChoice = () => {
    const day = pickedDay();
    return day ? typedChoice(`${day} ${pickedTime()}`) : undefined;
  };
  const choose = (remindAt: number | null) => {
    isOpen.set(false);
    props.onChange(remindAt);
  };
  return (
    <Popover
      open={isOpen()}
      onOpenChange={({ open }) => {
        isOpen.set(open);
        pickedDay.set(null);
      }}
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
          accessibilityLabel="Time of the reminder"
          class="h-7 flex-row items-center rounded-(--radius) border border-border bg-background px-2"
          segmentClass="rounded px-0.5 text-[13px] text-foreground focus:bg-selected"
          separatorClass="text-[13px] text-faint"
        />
        <View class="flex-1" />
        <If when={pickedChoice()}>
          {(choice) => <Button label={choice().timeLabel} look="confirm" onPress={() => choose(choice().until)} />}
        </If>
      </View>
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
      <View class="flex-row items-center gap-2">
        <Text class="text-xs font-semibold text-faint">Steps</Text>
        <If when={props.todo.steps.length > 0}>
          <Text class="text-xs text-faint">{`${props.todo.stepsDone}/${props.todo.steps.length}`}</Text>
        </If>
      </View>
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

