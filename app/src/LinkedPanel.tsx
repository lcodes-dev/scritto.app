// What is tied to a conversation, a to-do or a note: a quiet line under a conversation's
// subject, and the Linked card beside a to-do or a note.
import type { JSX } from "nsh";
import { Text, View } from "nsh";
import { Button as BaseButton } from "nsh/base";
import type { LinkedItem } from "./core-types/LinkedItem";
import { showEvent, showNote, showTodo } from "./store";
import { Icon, type IconName } from "./ui/Icon";

export function LinkedCard(props: { count: number; children: JSX.Element; footer?: JSX.Element }) {
  return (
    <View class="overflow-hidden rounded-(--radius-card) border border-border bg-card shadow-sm">
      <View class="flex-row items-center px-3.5 py-3">
        <Text role="header" class="flex-1 text-[13.5px] font-semibold text-foreground">Linked</Text>
        <Text class="text-xs text-faint">{String(props.count)}</Text>
      </View>
      {props.children}
      <If when={props.footer}>
        <View class="border-t border-border bg-background px-2 py-1.5">{props.footer}</View>
      </If>
    </View>
  );
}

export function LinkedGroup(props: { title: string; icon: IconName; children: JSX.Element }) {
  return (
    <View class="gap-1 border-t border-border px-2 pb-2 pt-2.5">
      <View class="flex-row items-center gap-1.5 px-1.5">
        <Icon name={props.icon} size={13} color="faint" />
        <Text class="text-xs text-muted-foreground">{props.title}</Text>
      </View>
      {props.children}
    </View>
  );
}

/** A row of a group: its mark, a title that opens it, and a line under it. */
export function LinkedRow(props: {
  lead: JSX.Element;
  title: string;
  detail: string;
  onOpen: () => void;
  isDone?: boolean;
  isDue?: boolean;
  detailIsQuote?: boolean;
  action?: JSX.Element;
}) {
  return (
    <View class={`flex-row items-start gap-2 rounded-lg px-1.5 py-1.5 ${props.isDue ? "bg-warn-soft" : ""}`}>
      <View class="pt-0.5">{props.lead}</View>
      <BaseButton onPress={props.onOpen} accessibilityLabel={props.detail ? `${props.title}, ${props.detail}` : props.title} class="flex-1 gap-px">
        <Text class={`text-[13px] ${props.isDone ? "text-faint line-through" : "text-foreground"}`}>{props.title}</Text>
        <If when={props.detail}>
          <Text
            class={`line-clamp-3 text-xs ${props.isDue ? "text-warn" : "text-muted-foreground"} ${props.detailIsQuote ? "mt-1 border-l-2 border-warn/50 pl-2" : ""}`}
          >
            {props.detail}
          </Text>
        </If>
      </BaseButton>
      {props.action}
    </View>
  );
}

const KIND_ICONS: Record<string, IconName> = { issue: "link", todo: "todo", event: "calendar", note: "note" };

/** What is tied to a conversation, on one quiet line under its subject: a press opens it. */
export function LinkedLine(props: { items: LinkedItem[] }) {
  const open = (item: LinkedItem) => {
    if (item.kind === "todo" || item.kind === "issue") showTodo(item.id);
    if (item.kind === "event") showEvent(item.id);
    if (item.kind === "note") showNote(item.id);
  };
  return (
    <View class="flex-row flex-wrap items-center gap-x-1 gap-y-0.5">
      <Each of={props.items} key={(item) => `${item.kind} ${item.id}`}>
        {(item, index) => (
          <View class="flex-row items-center gap-1">
            <If when={index() > 0}>
              <Text class="text-xs text-faint">·</Text>
            </If>
            <BaseButton
              onPress={() => open(item())}
              accessibilityLabel={item().detail ? `${item().title}, ${item().detail}` : item().title}
              tooltip={item().detail || undefined}
              class="flex-row items-center gap-1.5 rounded-md px-1 py-0.5 hover:bg-hover"
            >
              <Icon name={KIND_ICONS[item().kind] ?? "link"} size={13} color="faint" />
              <Text class={`text-[12.5px] ${item().isDone ? "text-faint line-through" : "text-muted-foreground"}`}>
                {item().title}
              </Text>
              <If when={item().kind === "event" || item().isDue}>
                <Text class={`text-[12.5px] ${item().isDue ? "text-warn" : "text-faint"}`}>{item().detail}</Text>
              </If>
            </BaseButton>
          </View>
        )}
      </Each>
    </View>
  );
}
