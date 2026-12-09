// The Linked card beside a conversation, a to-do or a note: what is tied to it, by kind.
import type { JSX } from "nsh";
import { Text, View } from "nsh";
import { Button as BaseButton } from "nsh/base";
import type { LinkedItem } from "./core-types/LinkedItem";
import { perform, showEvent, showNote, showTodo, unlinkIssueFromEmail } from "./store";
import { Button } from "./ui/Button";
import { DoneCheck } from "./ui/DoneCheck";
import { Icon, type IconName } from "./ui/Icon";
import { CARD_SHADOW } from "./ui/Layout";

export function LinkedCard(props: { count: number; children: JSX.Element; footer?: JSX.Element }) {
  return (
    <View class={`overflow-hidden rounded-(--radius-card) border border-border bg-card ${CARD_SHADOW}`}>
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

const GROUPS: { kind: string; title: string; icon: IconName }[] = [
  { kind: "issue", title: "Issues", icon: "link" },
  { kind: "todo", title: "To-dos", icon: "todo" },
  { kind: "event", title: "Events", icon: "calendar" },
  { kind: "note", title: "Notes", icon: "note" },
];

/** The conversation's Linked card: its issues and to-dos (both ticked off here), events and notes. */
export function LinkedPanel(props: { items: LinkedItem[]; footer: JSX.Element }) {
  const itemsOf = (kind: string) => props.items.filter((item) => item.kind === kind);
  return (
    <View class="w-[270px] self-start">
      <LinkedCard count={props.items.length} footer={props.footer}>
        <Each of={GROUPS.filter((group) => itemsOf(group.kind).length > 0)} key={(group) => group.kind}>
          {(group) => (
            <LinkedGroup title={group().title} icon={group().icon}>
              <Each of={itemsOf(group().kind)} key={(item) => item.id}>
                {(item) => <ConversationLinkedRow item={item()} />}
              </Each>
            </LinkedGroup>
          )}
        </Each>
      </LinkedCard>
    </View>
  );
}

function ConversationLinkedRow(props: { item: LinkedItem }) {
  const isTodoOrIssue = () => props.item.kind === "todo" || props.item.kind === "issue";
  const open = () => {
    if (isTodoOrIssue()) showTodo(props.item.id);
    if (props.item.kind === "event") showEvent(props.item.id);
    if (props.item.kind === "note") showNote(props.item.id);
  };
  return (
    <LinkedRow
      lead={
        <If
          when={isTodoOrIssue()}
          else={<Icon name={props.item.kind === "event" ? "calendar" : "note"} size={15} color="muted-foreground" />}
        >
          <DoneCheck
            isDone={props.item.isDone}
            colour="#9aa0aa"
            size={15}
            label={props.item.title}
            onChange={(isDone) => perform({ type: isDone ? "markTodoDone" : "markTodoNotDone", todoId: props.item.id })}
          />
        </If>
      }
      title={props.item.title}
      detail={props.item.detail}
      onOpen={open}
      isDone={props.item.isDone}
      isDue={props.item.isDue}
      detailIsQuote={props.item.kind === "note"}
      action={
        <If when={props.item.kind === "issue"}>
          <Button
            label={`Unlink ${props.item.title}`}
            icon="close"
            look="quiet"
            hideLabel
            onPress={() => unlinkIssueFromEmail(props.item.id)}
          />
        </If>
      }
    />
  );
}
