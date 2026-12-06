// The Linked panel beside a conversation: its to-dos (tick them here), events and notes.
import type { JSX } from "nsh";
import { Text, View } from "nsh";
import { Button as BaseButton } from "nsh/base";
import type { LinkedItem } from "./core-types/LinkedItem";
import { perform, showEvent, showNote, showTodo } from "./store";
import { DoneCheck } from "./ui/DoneCheck";
import { Icon, type IconName } from "./ui/Icon";

const GROUPS: { kind: string; title: string; icon: IconName }[] = [
  { kind: "todo", title: "To-dos", icon: "todo" },
  { kind: "event", title: "Events", icon: "calendar" },
  { kind: "note", title: "Notes", icon: "note" },
];

export function LinkedPanel(props: { items: LinkedItem[]; footer: JSX.Element }) {
  const itemsOf = (kind: string) => props.items.filter((item) => item.kind === kind);
  return (
    <View class="w-[270px] self-start overflow-hidden rounded-(--radius-card) border border-border bg-card shadow-sm">
      <View class="flex-row items-center px-3.5 py-3">
        <Text role="header" class="flex-1 text-[13.5px] font-semibold text-foreground">Linked</Text>
        <Text class="text-xs text-faint">{String(props.items.length)}</Text>
      </View>
      <Each of={GROUPS.filter((group) => itemsOf(group.kind).length > 0)} key={(group) => group.kind}>
        {(group) => (
          <View class="gap-1 border-t border-border px-2 pb-2 pt-2.5">
            <View class="flex-row items-center gap-1.5 px-1.5">
              <Icon name={group().icon} size={13} color="faint" />
              <Text class="text-xs text-muted-foreground">{group().title}</Text>
            </View>
            <Each of={itemsOf(group().kind)} key={(item) => item.id}>
              {(item) => <LinkedRow item={item()} />}
            </Each>
          </View>
        )}
      </Each>
      <View class="border-t border-border bg-background px-2 py-1.5">{props.footer}</View>
    </View>
  );
}

function LinkedRow(props: { item: LinkedItem }) {
  const open = () => {
    if (props.item.kind === "todo") showTodo(props.item.id);
    if (props.item.kind === "event") showEvent(props.item.id);
    if (props.item.kind === "note") showNote(props.item.id);
  };
  return (
    <View class={`flex-row items-start gap-2 rounded-lg px-1.5 py-1.5 ${props.item.isDue ? "bg-warn-soft" : ""}`}>
      <View class="pt-0.5">
        <If
          when={props.item.kind === "todo"}
          else={<Icon name={props.item.kind === "event" ? "calendar" : "note"} size={15} color="muted-foreground" />}
        >
          <DoneCheck
            isDone={props.item.isDone}
            colour="#9aa0aa"
            size={15}
            label={props.item.title}
            onChange={(isDone) =>
              perform({ type: isDone ? "markTodoDone" : "markTodoNotDone", todoId: props.item.id })
            }
          />
        </If>
      </View>
      <BaseButton onPress={open} accessibilityLabel={`${props.item.title}, ${props.item.detail}`} class="flex-1 gap-px">
        <Text class={`text-[13px] ${props.item.isDone ? "text-faint line-through" : "text-foreground"}`}>
          {props.item.title}
        </Text>
        <If when={props.item.detail}>
          <Text
            class={`line-clamp-2 text-xs ${props.item.isDue ? "text-warn" : "text-muted-foreground"} ${props.item.kind === "note" ? "border-l-2 border-warn/50 pl-2" : ""}`}
          >
            {props.item.detail}
          </Text>
        </If>
      </BaseButton>
    </View>
  );
}
