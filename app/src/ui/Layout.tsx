// The pieces every page is built from, so density, rows and labels match everywhere.
import type { JSX } from "nsh";
import { Text, View } from "nsh";

export const COLUMN_WIDTH = 760;

/** The bar at the top of a page: its title, then whatever the page puts on the right. */
export function PageHeader(props: { title: string; children?: JSX.Element }) {
  return (
    <View class="h-[50px] flex-row items-center gap-2 border-b border-border bg-card px-4">
      <Text role="header" class="text-[15px] font-semibold text-foreground">
        {props.title}
      </Text>
      <View class="flex-1" />
      {props.children}
    </View>
  );
}

/** The calm centered column pages show their content in. */
export function PageColumn(props: { children?: JSX.Element }) {
  return (
    <View class="w-full self-center px-6 pb-10 pt-6" style={{ maxWidth: COLUMN_WIDTH + 48 }}>
      {props.children}
    </View>
  );
}

/** The small grey label above a group of rows. */
export function SectionLabel(props: { text: string; count?: number }) {
  return (
    <View role="header" class="flex-row items-center gap-2 px-1 pb-2 pt-5">
      <Text class="text-xs font-semibold text-faint">{props.text}</Text>
      <If when={props.count !== undefined}>
        <Text class="text-xs text-faint">{String(props.count)}</Text>
      </If>
    </View>
  );
}

/** A rounded card holding rows. */
export function Card(props: { children?: JSX.Element }) {
  return <View class="overflow-hidden rounded-xl border border-border bg-card">{props.children}</View>;
}
