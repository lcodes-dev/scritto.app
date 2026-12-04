// Inbox: list only, with search. Activating a row opens the email on top.
import { Input, Scroll, Text, View } from "nsh";
import { Button } from "nsh/base";
import { inbox, open, query, setQuery, type MessageSummary } from "./store";
import { Avatar, Card, Chip, MAX_COLUMN, SectionLabel } from "./ui";

export function InboxPage() {
  return (
    <View class="flex-1">
      <View class="flex-row items-center px-7 py-2.5 border-b border-border">
        <Text class="text-foreground text-[15px] font-semibold flex-1" accessibilityRole="header">Inbox</Text>
        <Input
          value={query()}
          onChange={({ value }) => setQuery(value)}
          placeholder="Search people, subjects"
          accessibilityLabel="Search"
          class="w-64 h-7 px-2.5 rounded-[7px] border border-border bg-muted text-foreground text-[13px] placeholder:text-faint focus:border-ring"
        />
      </View>
      <Scroll class="flex-1">
        <View class="w-full self-center px-7 pb-10" style={{ maxWidth: MAX_COLUMN + 56 }}>
          <SectionLabel text="Today" count={inbox().messages.length} />
          <Card>
            <Each of={inbox().messages}>{(m) => <InboxRow message={m()} />}</Each>
          </Card>
          <If when={inbox().messages.length === 0}>
            <Text class="text-muted-foreground py-4">{`No emails match “${query()}”.`}</Text>
          </If>
        </View>
      </Scroll>
    </View>
  );
}

function InboxRow(props: { message: MessageSummary }) {
  const m = props.message;
  const weight = m.unread ? "font-semibold" : "font-normal";
  return (
    <Button
      onPress={() => open(m.id)}
      accessibilityLabel={`${m.unread ? "Unread. " : ""}${m.fromName}, ${m.subject}, ${m.timeLabel}`}
      class="flex-row items-start gap-3 px-3.5 py-[11px] border-b border-border hover:bg-hover focus:bg-selection"
    >
      <View class={`w-1.5 h-1.5 rounded-full mt-[7px] ${m.unread ? "bg-primary" : ""}`} />
      <Avatar name={m.fromName} />
      <View class="flex-1 gap-0.5">
        <View class="flex-row items-center gap-1.5">
          <Text class={`text-foreground flex-1 ${m.unread ? "font-semibold" : "font-medium"}`} style={{ numberOfLines: 1 }}>
            {m.fromName}
          </Text>
          <If when={m.hasAttachment}>
            <Text class="text-faint text-xs">📎</Text>
          </If>
          <Text class="text-faint text-xs">{m.timeLabel}</Text>
        </View>
        <Text class={`text-foreground ${weight}`} style={{ numberOfLines: 1 }}>{m.subject}</Text>
        <Text class="text-muted-foreground text-[12.5px]" style={{ numberOfLines: 1 }}>{m.preview}</Text>
        <If when={m.linkedTodo}>
          <View class="pt-1">
            <Chip text={m.linkedTodo!} />
          </View>
        </If>
      </View>
    </Button>
  );
}
