// What is tied to a conversation, on one quiet line under its subject.
import { Text, View } from "nsh";
import { Button as BaseButton } from "nsh/base";
import type { LinkedItem } from "./core-types/LinkedItem";
import { showEvent, showNote, showTodo } from "./store";
import { Icon, type IconName } from "./ui/Icon";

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
