// Today: one calm column. Needs you, then Coming up, then bundles.
import { Scroll, Text, View } from "nsh";
import { Button } from "nsh/base";
import { open, send, today, type BundleCard, type TodayRow } from "./store";
import { Card, Heading, MAX_COLUMN, Plain, SectionLabel, glyph, longDate, tint } from "./ui";

export function TodayPage() {
  return (
    <Scroll class="flex-1">
      <View class="w-full self-center px-7 pb-10" style={{ maxWidth: MAX_COLUMN + 56 }}>
        <Text class="text-foreground text-[28px] font-semibold pt-7" accessibilityRole="header">
          {today().greeting}
        </Text>
        <Text class="text-muted-foreground">{longDate()}</Text>

        <Heading text="Needs you" />
        <Each of={today().needsYou}>
          {(section) => (
            <View>
              <SectionLabel text={section().title} count={section().rows.length} />
              <Card>
                <Each of={section().rows}>{(row) => <TodayRowView row={row()} />}</Each>
              </Card>
            </View>
          )}
        </Each>
        <If when={today().needsYou.length === 0}>
          <Text class="text-muted-foreground py-3">All clear.</Text>
        </If>

        <Heading text="Coming up" />
        <SectionLabel text="Today" />
        <Card>
          <Each of={today().comingUp}>{(row) => <TodayRowView row={row()} />}</Each>
        </Card>

        <Heading text="Bundles" />
        <View class="flex-row flex-wrap gap-3 pt-2">
          <Each of={today().bundles}>{(b) => <BundleTile bundle={b()} />}</Each>
        </View>
      </View>
    </Scroll>
  );
}

function TodayRowView(props: { row: TodayRow }) {
  const r = props.row;
  const c = tint[r.kind];
  const body = (
    <View class="flex-row items-start gap-3 px-3.5 py-2.5 border-b border-border">
      <View class={`w-[3px] self-stretch rounded-sm bg-${c}`} />
      <Text class={`text-${c} w-[18px] text-center`} accessibilityElementsHidden>{glyph[r.kind]}</Text>
      <View class="flex-1 gap-0.5">
        <Text class="text-foreground font-medium" style={{ numberOfLines: 1 }}>{r.title}</Text>
        <Text class="text-muted-foreground text-[12.5px]" style={{ numberOfLines: 1 }}>{r.detail}</Text>
        <If when={r.kind === "newSender" && r.messageId}>
          <View class="flex-row gap-1.5 pt-1.5">
            <Plain label="Allow" onPress={() => send({ type: "decideSender", id: r.messageId!, decision: "allow" })} />
            <Plain label="Block sender" onPress={() => send({ type: "decideSender", id: r.messageId!, decision: "blockSender" })} />
            <Plain label="Block domain" onPress={() => send({ type: "decideSender", id: r.messageId!, decision: "blockDomain" })} />
          </View>
        </If>
      </View>
      <Text class="text-faint text-xs font-mono">{r.timeLabel}</Text>
    </View>
  );
  // A row that leads to an email is one button (click, Return/Space, VoiceOver).
  // New-sender rows keep their three buttons as separate controls instead.
  return r.messageId && r.kind !== "newSender" ? (
    <Button
      onPress={() => open(r.messageId!)}
      accessibilityLabel={`${r.title}, ${r.detail}, ${r.timeLabel}`}
      class="hover:bg-hover focus:bg-selection"
    >
      {body}
    </Button>
  ) : (
    body
  );
}

function BundleTile(props: { bundle: BundleCard }) {
  const b = props.bundle;
  return (
    <View
      class="flex-row items-center gap-2.5 p-3 rounded-xl border border-border bg-card"
      style={{ flexGrow: 1, flexBasis: 220 }}
      accessible
      accessibilityLabel={`${b.name}, ${b.count} emails from ${b.senders.join(", ")}`}
    >
      <View class="w-8 h-8 rounded-[9px] bg-primary/15 items-center justify-center">
        <Text class="text-primary">{b.name === "Newsletters" ? "▤" : "◉"}</Text>
      </View>
      <View class="flex-1 gap-px">
        <Text class="text-foreground font-medium">{`${b.name} · ${b.count}`}</Text>
        <Text class="text-muted-foreground text-xs" style={{ numberOfLines: 1 }}>{b.senders.join(", ")}</Text>
      </View>
    </View>
  );
}
