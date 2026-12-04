// Shared pieces, so density, row style and section labels match on every page.
import type { JSX } from "nsh";
import { Text, View } from "nsh";
import { Button } from "nsh/base";
import type { RowKind } from "./store";

export const MAX_COLUMN = 760;

export const tint: Record<RowKind, string> = {
  reply: "primary", newToRead: "primary", newSender: "primary",
  todo: "ok", reminder: "warn", event: "muted-foreground",
};

export const glyph: Record<RowKind, string> = {
  reply: "↩", todo: "✓", reminder: "◔", newToRead: "✉", newSender: "+", event: "▦",
};

/** Small grey label above each group. */
export function SectionLabel(props: { text: string; count?: number }) {
  return (
    <View class="flex-row gap-1.5 pt-[18px] pb-1" accessibilityRole="header">
      <Text class="text-faint text-xs font-semibold">{props.text}</Text>
      <If when={props.count !== undefined}>
        <Text class="text-faint text-xs">{String(props.count)}</Text>
      </If>
    </View>
  );
}

/** A big page heading ("Needs you", "Coming up"). */
export function Heading(props: { text: string }) {
  return (
    <Text class="text-foreground text-[15px] font-semibold pt-6" accessibilityRole="header">
      {props.text}
    </Text>
  );
}

/** Rounded card holding rows. */
export function Card(props: { children?: JSX.Element }) {
  return <View class="rounded-xl border border-border bg-card overflow-hidden">{props.children}</View>;
}

/** Plain bordered button: blue is kept for the final confirm. */
export function Plain(props: { label: string; onPress: () => void; hint?: string }) {
  return (
    <Button
      onPress={props.onPress}
      accessibilityHint={props.hint}
      class="h-[26px] px-2.5 rounded-[7px] border border-border bg-card justify-center hover:bg-muted active:opacity-60 focus:border-ring"
    >
      <Text class="text-foreground text-[12.5px] font-medium">{props.label}</Text>
    </Button>
  );
}

/** A small tinted chip ("✓ Send the Q4 deck"). */
export function Chip(props: { text: string; color?: string }) {
  const c = props.color ?? "ok";
  return (
    <View class={`flex-row self-start rounded-md px-[7px] py-0.5 bg-${c}/15`}>
      <Text class={`text-${c} text-[11.5px] font-medium`}>{`✓ ${props.text}`}</Text>
    </View>
  );
}

/** Initials on a colour picked from the name, as the Swift sample does. */
export function Avatar(props: { name: string }) {
  const initials = props.name.split(" ").slice(0, 2).map((w) => w[0] ?? "").join("");
  let sum = 0;
  for (const ch of props.name) sum += ch.codePointAt(0) ?? 0;
  const hue = sum % 360;
  return (
    <View
      class="w-8 h-8 rounded-full items-center justify-center"
      style={{ backgroundColor: `hsl(${hue}, 40%, 58%)` }}
      accessibilityElementsHidden
    >
      <Text class="text-white text-xs font-semibold">{initials}</Text>
    </View>
  );
}

/** Today's date, written out ("Friday 4 December"). */
export function longDate(d = new Date()) {
  const days = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];
  const months = ["January", "February", "March", "April", "May", "June", "July", "August",
    "September", "October", "November", "December"];
  return `${days[d.getDay()]} ${d.getDate()} ${months[d.getMonth()]} ${d.getFullYear()}`;
}
