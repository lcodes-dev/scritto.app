// What is tied to a conversation, on one quiet line under its subject.
import { Text, View } from "nsh";
import { Button as BaseButton } from "nsh/base";
import type { LinkedItem } from "./core-types/LinkedItem";
import { openLinked, perform, showEvent, showNote, showTodo, unlinkIssueFromEmail } from "./store";
import { DoneCheck } from "./ui/DoneCheck";
import { Icon, type IconName } from "./ui/Icon";

const KIND_ICONS: Record<string, IconName> = { issue: "link", todo: "todo", event: "calendar", note: "note" };

/** What is tied to a conversation, on one quiet line under its subject: a press opens it,
 * a to-do's box ticks it off, and an issue's × unlinks it. */
export function LinkedLine(props: { items: LinkedItem[] }) {
  const open = (item: LinkedItem) =>
    openLinked(() => {
      if (item.kind === "todo" || item.kind === "issue") showTodo(item.id);
      if (item.kind === "event") showEvent(item.id);
      if (item.kind === "note") showNote(item.id);
    });
  return (
    <View class="flex-row flex-wrap items-center gap-x-1 gap-y-0.5">
      <Each of={props.items} key={(item) => `${item.kind} ${item.id}`}>
        {(item, index) => (
          <View class="group flex-row items-center gap-1">
            <If when={index() > 0}>
              <Text class="text-xs text-faint">·</Text>
            </If>
            <If when={item().kind === "todo" || item().kind === "issue"}>
              <DoneCheck
                isDone={item().isDone}
                colour="#9aa0aa"
                size={13}
                label={item().title}
                onChange={(isDone) => perform({ type: isDone ? "markTodoDone" : "markTodoNotDone", todoId: item().id })}
              />
            </If>
            <BaseButton
              onPress={() => open(item())}
              accessibilityLabel={item().detail ? `${item().title}, ${item().detail}` : item().title}
              tooltip={item().detail || undefined}
              class="flex-row items-center gap-1.5 rounded-md px-1 py-0.5 hover:bg-hover"
            >
              <If when={item().kind !== "todo"}>
                <Icon name={KIND_ICONS[item().kind] ?? "link"} size={13} color="faint" />
              </If>
              <Text class={`text-[12.5px] ${item().isDone ? "text-faint line-through" : "text-muted-foreground"}`}>
                {item().title}
              </Text>
              <If when={item().kind === "event" || item().isDue}>
                <Text class={`text-[12.5px] ${item().isDue ? "text-warn" : "text-faint"}`}>{item().detail}</Text>
              </If>
            </BaseButton>
            <If when={item().kind === "issue"}>
              <BaseButton
                onPress={() => unlinkIssueFromEmail(item().id)}
                accessibilityLabel={`Unlink ${item().title}`}
                tooltip="Unlink from this email"
                class="rounded-md p-0.5 opacity-0 hover:bg-hover group-hover:opacity-100 focus-visible:opacity-100"
              >
                <Icon name="close" size={12} color="faint" />
              </BaseButton>
            </If>
          </View>
        )}
      </Each>
    </View>
  );
}
