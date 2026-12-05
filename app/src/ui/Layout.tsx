// The pieces every page is built from, so density, rows and labels match everywhere.
import type { JSX } from "nsh";
import { Text, token, View } from "nsh";
import { Button as BaseButton } from "nsh/base";
import { writeEmail } from "../Composer";
import { Icon, type IconName } from "./Icon";

export const COLUMN_WIDTH = 760;

/** Big titles take the theme's heading font; themes without one keep the system font. */
export const headingFont = () => ({ fontFamily: token("font-heading") });

/** The bar at the top of a page: its title, whatever the page puts on the right, and Write. */
export function PageHeader(props: { title: string; children?: JSX.Element }) {
  return (
    <View class="h-[50px] flex-row items-center gap-1.5 border-b border-border bg-card px-4">
      <Text role="header" class="mr-2 line-clamp-1 text-base font-semibold text-foreground" style={headingFont()}>
        {props.title}
      </Text>
      <View class="flex-1" />
      {props.children}
      <WriteButton size={30} />
    </View>
  );
}

/** The square pen button that starts a new email. */
export function WriteButton(props: { size: number; isOnSidebar?: boolean }) {
  return (
    <BaseButton
      onPress={() => writeEmail({ type: "new" })}
      accessibilityLabel="New email"
      accessibilityHint="Ctrl or ⌘ N"
      tooltip="New email"
      class={`items-center justify-center rounded-(--radius) border ${
        props.isOnSidebar ? "border-sidebar-border bg-sidebar-control hover:bg-sidebar-hover" : "border-border bg-card hover:bg-hover"
      }`}
      style={{ width: props.size, height: props.size }}
    >
      <Icon name="write" color={props.isOnSidebar ? "sidebar-foreground" : "foreground"} />
    </BaseButton>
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
  return <View class="overflow-hidden rounded-(--radius-card) border border-border bg-card shadow-sm">{props.children}</View>;
}

/** A heading inside a card, above its own group of rows. */
export function CardGroupLabel(props: { text: string; count: number; icon: IconName }) {
  return (
    <View role="header" class="flex-row items-center gap-[7px] border-t border-border px-4 pb-1.5 pt-3.5 first:border-t-0">
      <Icon name={props.icon} size={15} color="faint" />
      <Text class="text-[12.5px] font-semibold text-muted-foreground">{props.text}</Text>
      <Text class="text-[12.5px] text-faint">{String(props.count)}</Text>
    </View>
  );
}
