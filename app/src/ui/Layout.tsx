// The pieces every page is built from, so density, rows and labels match everywhere.
import type { JSX } from "nsh";
import { Image, Text, token, View } from "nsh";
import appLogo from "../../assets/app-icons/paper.svg";
import { Icon, type IconName } from "./Icon";

export const COLUMN_WIDTH = 760;

/** Big titles take the theme's heading font; themes without one keep the system font. */
export const headingFont = () => ({ fontFamily: token("font-heading") });

/** The app's logo and greeting at the top of the first screens. */
export function WelcomeHeading() {
  return (
    <View class="pt-6">
      <Image src={appLogo} accessibilityElementsHidden style={{ width: 64, height: 64 }} />
      <Text role="header" class="pb-1 pt-4 text-[28px] font-semibold text-foreground" style={headingFont()}>
        Welcome to Scritto
      </Text>
    </View>
  );
}

/** The bar at the top of a page: its title, and whatever the page puts on the right. */
export function PageHeader(props: { title: string; children?: JSX.Element }) {
  return (
    <View class="h-[50px] flex-row items-center gap-1.5 border-b border-border bg-card px-4">
      <Text role="header" class="mr-2 line-clamp-1 text-base font-semibold text-foreground" style={headingFont()}>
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
    <View role="header" class="flex-row items-center gap-2 px-1 pb-2.5 pt-6">
      <Text class="text-[14.5px] font-semibold text-foreground">{props.text}</Text>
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
export function CardGroupLabel(props: { text: string; count: number; icon: IconName; note?: string }) {
  return (
    <View role="header" class="flex-row items-center gap-[7px] border-t border-border px-4 pb-1.5 pt-3.5 first:border-t-0">
      <Icon name={props.icon} size={15} color="faint" />
      <Text class="text-[12.5px] font-semibold text-muted-foreground">{props.text}</Text>
      <Text class="flex-1 text-[12.5px] text-faint">{String(props.count)}</Text>
      <If when={props.note}>
        <Text class="text-xs text-muted-foreground">{props.note!}</Text>
      </If>
    </View>
  );
}
