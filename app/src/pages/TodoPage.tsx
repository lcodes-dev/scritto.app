// To-do: one column of to-dos by when they are due, with the picked one's
// details beside it. Typing "Call Anna tomorrow #work" sets the day and list.
import { Scroll, signal, Text, View } from "nsh";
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
import { Card, CARD_SHADOW, PageHeader } from "../ui/Layout";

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
          <View class="w-full max-w-[660px] self-center px-6 pb-10 pt-6">
            <AddTodoField />
            <Each of={todos().groups} key={(group) => group.title}>
              {(group) => (
                <View>
                  <GroupLabel text={group().title} count={group().rows.length} isOverdue={group().isOverdue} />
                  <Card>
                    <Each of={group().rows} key={(row) => row.todoId}>
                      {(row, index) => <TodoRowView row={row()} groupTitle={group().title} isFirst={index() === 0} />}
                    </Each>
                  </Card>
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
                class="mb-2 mt-5 flex-row items-center gap-1.5 self-start rounded-md px-1.5 py-1 hover:bg-hover"
              >
                <Icon name={showsDone() ? "chevronDown" : "next"} size={13} color="faint" />
                <Text class="text-[13.5px] font-semibold text-muted-foreground">{`Done  ${todos().done.length}`}</Text>
              </BaseButton>
              <If when={showsDone()}>
                <Card>
                  <Each of={todos().done} key={(row) => row.todoId}>
                    {(row, index) => <TodoRowView row={row()} groupTitle="Done" isFirst={index() === 0} />}
                  </Each>
                </Card>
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
      trigger={<PopupTrigger label="List" icon="add" isOpen={isOpen()} />}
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
    <View class={`mb-1 h-11 flex-row items-center gap-2 rounded-xl border border-border bg-card px-3.5 ${CARD_SHADOW}`}>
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
    <View role="header" class="flex-row items-center gap-2 px-1.5 pb-2 pt-5">
      <Text class={`text-[13.5px] font-semibold ${props.isOverdue ? "text-destructive" : "text-foreground"}`}>{props.text}</Text>
      <Text class="text-[13px] text-faint">{String(props.count)}</Text>
    </View>
  );
}

/** One line under the title: when (unless the group says it), and where it came from. */
function TodoRowView(props: { row: TodoRow; groupTitle: string; isFirst: boolean }) {
  const row = () => props.row;
  const sourceLine = () =>
    [
      props.groupTitle === row().dueLabel ? "" : row().dueLabel,
      row().remindLabel,
      row().fromSender ? `from ${row().fromSender}` : "",
      row().note ? `from the note ${row().note!.title}` : "",
      row().imported ? `${row().imported!.serviceName} ${row().imported!.label}` : "",
    ]
      .filter(Boolean)
      .join(" · ");
  const selected = () => shownTodo()?.todoId === row().todoId;
  return (
    <View
      class={`flex-row items-start gap-3 py-2.5 pl-3.5 pr-4 ${props.isFirst ? "" : "border-t border-border"} ${selected() ? "bg-selected" : "hover:bg-hover"}`}
    >
      <If when={selected()}>
        <View class="absolute bottom-0 left-0 top-0 w-[2px] bg-primary" />
      </If>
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
          class={`text-[13.5px] ${row().isDone ? "text-faint line-through" : "text-foreground"}`}
        >
          {row().title}
        </Text>
        <If when={sourceLine()}>
          <Text class={`text-xs ${row().isOverdue ? "text-destructive" : "text-muted-foreground"}`}>{sourceLine()}</Text>
        </If>
      </BaseButton>
    </View>
  );
}
