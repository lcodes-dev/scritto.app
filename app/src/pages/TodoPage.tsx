// To-do: one column of to-dos by when they are due, with the picked one's
// details beside it. Typing "Call Anna tomorrow #work" sets the day and list.
import { openUrl, Scroll, signal, Text, View } from "nsh";
import { Button as BaseButton, Input, Popover } from "nsh/base";
import type { TodoList } from "../core-types/TodoList";
import type { TodoRow } from "../core-types/TodoRow";
import {
  addTodo,
  addTodoList,
  chooseTodoList,
  perform,
  removeTodoList,
  showTodo,
  shownTodo,
  todoListId,
  todos,
  typedTodo,
} from "../store";
import { TodoPanel } from "../TodoPanel";
import { PopupTrigger } from "../ui/Button";
import { DoneCheck } from "../ui/DoneCheck";
import { Icon } from "../ui/Icon";
import { PageHeader } from "../ui/Layout";

export function TodoPage() {
  const showsDone = signal(false);
  return (
    <View class="flex-1">
      <PageHeader title="To-do">
        <If when={todos().lists.length > 0}>
          <View class="flex-row items-center gap-1">
            <ListChip name="All" count={todos().openCount} listId={null} />
            <Each of={todos().lists} key={(list) => list.listId}>
              {(list) => <ListChip name={list().name} count={list().openCount} listId={list().listId} colour={list().colour} />}
            </Each>
          </View>
        </If>
        <ListsPopover />
      </PageHeader>
      <View class="flex-1 flex-row">
        <Scroll class="flex-1">
          <View class="w-full max-w-[640px] gap-0.5 self-center px-5 pb-10 pt-4">
            <AddTodoField />
            <Each of={todos().groups} key={(group) => group.title}>
              {(group) => (
                <View>
                  <GroupLabel text={group().title} count={group().rows.length} isOverdue={group().isOverdue} />
                  <Each of={group().rows} key={(row) => row.todoId}>
                    {(row) => <TodoRowView row={row()} />}
                  </Each>
                </View>
              )}
            </Each>
            <If when={todos().groups.length === 0}>
              <Text class="py-10 text-center text-[13px] text-muted-foreground">Nothing open here. All clear.</Text>
            </If>
            <If when={todos().done.length > 0}>
              <BaseButton
                onPress={() => showsDone.set(!showsDone())}
                accessibilityLabel={showsDone() ? "Hide done to-dos" : "Show done to-dos"}
                class="mt-3 flex-row items-center gap-1.5 rounded-md px-2 py-1 hover:bg-hover"
              >
                <Icon name={showsDone() ? "chevronDown" : "next"} size={13} color="faint" />
                <Text class="text-xs font-semibold text-faint">{`Done  ${todos().done.length}`}</Text>
              </BaseButton>
              <If when={showsDone()}>
                <Each of={todos().done} key={(row) => row.todoId}>
                  {(row) => <TodoRowView row={row()} />}
                </Each>
              </If>
            </If>
          </View>
        </Scroll>
        <View class="w-[380px] border-l border-border bg-card max-[820px]:hidden">
          {/* Keyed by the to-do, so its fields start over when another one is picked. */}
          <Each of={shownTodo() ? [shownTodo()!] : []} key={(todo) => todo.todoId}>
            {(todo) => <TodoPanel todo={todo()} />}
          </Each>
          <If when={!shownTodo()}>
            <View class="flex-1 items-center justify-center gap-1.5 px-10">
              <Icon name="todo" size={26} color="faint" />
              <Text class="text-[14px] font-semibold text-foreground">Pick a to-do</Text>
              <Text class="text-center text-[13px] text-muted-foreground">
                Its day, reminder, notes, steps and email show here.
              </Text>
            </View>
          </If>
        </View>
      </View>
    </View>
  );
}

function ListChip(props: { name: string; count: number; listId: string | null; colour?: string }) {
  const selected = () => todoListId() === props.listId;
  return (
    <BaseButton
      onPress={() => chooseTodoList(props.listId)}
      selected={selected()}
      accessibilityLabel={`${props.name}, ${props.count}`}
      class="h-7 flex-row items-center gap-1.5 rounded-full px-2.5 hover:bg-hover selected:bg-selected"
    >
      <If when={props.colour}>
        {(colour) => <View class="h-2 w-2 rounded-full" style={{ backgroundColor: colour() }} />}
      </If>
      <Text class={`text-[12.5px] text-foreground ${selected() ? "font-semibold" : ""}`}>{props.name}</Text>
      <Text class="text-[11.5px] text-faint">{String(props.count)}</Text>
    </BaseButton>
  );
}

/** Lists are only made when the person wants them: to-dos work fine without. */
function ListsPopover() {
  const isOpen = signal(false);
  const newName = signal("");
  const add = () => {
    if (!newName().trim()) return;
    addTodoList(newName(), null);
    newName.set("");
  };
  return (
    <Popover
      open={isOpen()}
      onOpenChange={({ open }) => isOpen.set(open)}
      align="end"
      offset={6}
      popupClass="w-[280px] gap-1 rounded-xl border border-border bg-card p-2 shadow-lg"
      trigger={<PopupTrigger label="Lists" icon="list" isOpen={isOpen()} />}
    >
      <Each of={todos().lists} key={(list) => list.listId}>
        {(list) => <ListRow list={list()} />}
      </Each>
      <If when={todos().lists.length === 0}>
        <Text class="px-1 pb-1 text-[12.5px] text-muted-foreground">
          No lists yet. To-dos work fine without them; add one to group things.
        </Text>
      </If>
      <Input
        value={newName()}
        onChange={({ value }) => newName.set(value)}
        onSubmit={add}
        placeholder="New list name"
        accessibilityLabel="New list name"
        class="mt-1 h-8 rounded-(--radius) border border-border bg-background px-2 text-[13px] text-foreground placeholder:text-faint"
      />
    </Popover>
  );
}

function ListRow(props: { list: TodoList }) {
  return (
    <View class="h-8 flex-row items-center gap-2 rounded-md px-1.5">
      <View class="h-2 w-2 rounded-full" style={{ backgroundColor: props.list.colour }} />
      <Text class="flex-1 text-[13px] text-foreground">{props.list.name}</Text>
      <BaseButton
        onPress={() => removeTodoList(props.list.listId)}
        accessibilityLabel={`Delete the list ${props.list.name}`}
        accessibilityHint="Its to-dos stay, without a list"
        class="h-6 w-6 items-center justify-center rounded-md hover:bg-hover"
      >
        <Icon name="close" size={13} />
      </BaseButton>
    </View>
  );
}

/** The day and list the typed words name show beside the field before Return adds it. */
function AddTodoField() {
  const typed = signal("");
  const preview = () => typedTodo(typed());
  const add = () => {
    if (!preview().title) return;
    const todoId = addTodo({ typed: typed(), listId: todoListId(), fromMessageId: null, dueOn: null });
    typed.set("");
    showTodo(todoId);
  };
  return (
    <View class="mb-2 h-10 flex-row items-center gap-2 rounded-xl border border-border bg-card px-3">
      <Icon name="add" size={16} color="faint" />
      <Input
        value={typed()}
        onChange={({ value }) => typed.set(value)}
        onSubmit={add}
        placeholder="Add a to-do… try “Call Anna tomorrow #work”"
        accessibilityLabel="Add a to-do"
        class="h-8 flex-1 text-[13.5px] text-foreground placeholder:text-faint"
      />
      <If when={preview().dueLabel}>
        {(dueLabel) => <PreviewChip icon="calendar" label={dueLabel()} />}
      </If>
      <If when={preview().listName}>
        {(listName) => <PreviewChip icon="list" label={preview().listIsNew ? `New list: ${listName()}` : listName()} />}
      </If>
    </View>
  );
}

function PreviewChip(props: { icon: "calendar" | "list"; label: string }) {
  return (
    <View class="flex-row items-center gap-1 rounded-md bg-primary-soft px-1.5 py-0.5">
      <Icon name={props.icon} size={12} color="primary" />
      <Text class="text-xs font-medium text-primary-soft-foreground">{props.label}</Text>
    </View>
  );
}

function GroupLabel(props: { text: string; count: number; isOverdue: boolean }) {
  return (
    <View role="header" class="flex-row items-center gap-2 px-2 pb-1 pt-4">
      <Text class={`text-xs font-semibold ${props.isOverdue ? "text-destructive" : "text-faint"}`}>{props.text}</Text>
      <Text class="text-xs text-faint">{String(props.count)}</Text>
    </View>
  );
}

function TodoRowView(props: { row: TodoRow }) {
  const row = () => props.row;
  const selected = () => shownTodo()?.todoId === row().todoId;
  return (
    <View
      class={`flex-row items-start gap-2.5 rounded-lg px-2 py-2 ${selected() ? "border border-border bg-card" : "hover:bg-hover"}`}
    >
      <View class="pt-0.5">
        <DoneCheck
          isDone={row().isDone}
          colour={row().colour}
          label={row().title}
          onChange={(isDone) =>
            perform(isDone ? { type: "markTodoDone", todoId: row().todoId } : { type: "markTodoNotDone", todoId: row().todoId })
          }
        />
      </View>
      <BaseButton onPress={() => showTodo(row().todoId)} accessibilityLabel={row().title} class="flex-1 gap-0.5">
        <Text
          class={`text-[14px] ${row().isDone ? "text-faint line-through" : "text-foreground"}`}
        >
          {row().title}
        </Text>
        <View class="flex-row flex-wrap items-center gap-x-2.5 gap-y-0.5">
          <If when={row().dueLabel}>
            <Text
              class={`text-xs ${row().isOverdue ? "font-medium text-destructive" : row().isDueToday ? "font-medium text-warn" : "text-muted-foreground"}`}
            >
              {row().dueLabel}
            </Text>
          </If>
          <If when={row().remindLabel}>
            <MetaItem icon="bell" text={row().remindLabel} />
          </If>
          <If when={row().stepsLabel}>
            <MetaItem icon="list" text={row().stepsLabel} />
          </If>
          <If when={row().hasNotes}>
            <MetaItem icon="note" text="" />
          </If>
          <If when={row().fromSender}>
            <MetaItem icon="mail" text={row().fromSender} />
          </If>
          <If when={row().note}>{(note) => <MetaItem icon="note" text={note().title} />}</If>
          <If when={row().imported}>
            {(imported) => (
              <BaseButton
                onPress={() => openUrl(imported().address)}
                accessibilityLabel={`Open ${imported().label} in ${imported().serviceName}`}
                class="flex-row items-center gap-1 rounded-[5px] px-1 hover:bg-hover"
              >
                <Text class="text-xs text-muted-foreground">{`${imported().serviceName} ${imported().label}`}</Text>
                <Icon name="arrow" size={11} color="faint" />
              </BaseButton>
            )}
          </If>
          <View class="flex-1" />
          <If when={row().listName}>
            <View class="flex-row items-center gap-1">
              <View class="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: row().colour }} />
              <Text class="text-xs text-faint">{row().listName}</Text>
            </View>
          </If>
        </View>
      </BaseButton>
    </View>
  );
}

function MetaItem(props: { icon: "bell" | "list" | "note" | "mail"; text: string }) {
  return (
    <View class="flex-row items-center gap-1">
      <Icon name={props.icon} size={12} color="faint" />
      <If when={props.text}>
        <Text class="text-xs text-muted-foreground">{props.text}</Text>
      </If>
    </View>
  );
}
