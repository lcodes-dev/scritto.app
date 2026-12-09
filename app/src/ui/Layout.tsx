// The pieces every page is built from, so density, rows and labels match everywhere.
import type { JSX } from "nsh";
import { Image, Text, token, View } from "nsh";
import appLogo from "../../assets/app-icons/paper.svg";
import { Icon, type IconName } from "./Icon";

export const COLUMN_WIDTH = 760;

/** The soft lift of a card off the page: a hairline shadow and a wide, faint one below. */
export const CARD_SHADOW =
  "shadow-[0_1px_1px_0_rgb(70_45_15/0.04),0_8px_24px_-14px_rgb(70_45_15/0.22)] dark:shadow-[0_1px_1px_0_rgb(0_0_0/0.3),0_8px_24px_-14px_rgb(0_0_0/0.7)]";

/** The hairline shadow of a control (a button, a field) that sits on a card or the page. */
export const CONTROL_SHADOW = "shadow-[0_1px_1px_0_rgb(70_45_15/0.04)] dark:shadow-[0_1px_1px_0_rgb(0_0_0/0.25)]";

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
    <View class="h-14 flex-row items-center gap-1.5 border-b border-border bg-page px-5">
      <Text role="header" class="mr-3 line-clamp-1 text-[20px] font-semibold text-foreground" style={headingFont()}>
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
    <View role="header" class="flex-row items-center gap-2 px-1 pb-2 pt-6">
      <Text class="text-[13px] font-medium text-muted-foreground">{props.text}</Text>
      <If when={props.count !== undefined}>
        <Text class="text-xs text-faint">{String(props.count)}</Text>
      </If>
    </View>
  );
}

/** A rounded card holding rows. */
export function Card(props: { children?: JSX.Element }) {
  return <View class={`overflow-hidden rounded-(--radius-card) border border-border bg-card ${CARD_SHADOW}`}>{props.children}</View>;
}

/** The title bar of a card: its name and count, and whatever the card puts on the right. */
export function CardHeader(props: { title: string; count?: number; children?: JSX.Element }) {
  return (
    <View role="header" class="min-h-[50px] flex-row items-center gap-2 px-4 py-2">
      <Text class="text-[15px] font-semibold text-foreground">{props.title}</Text>
      <If when={props.count !== undefined}>
        <Text class="text-[12.5px] text-faint">{String(props.count)}</Text>
      </If>
      <View class="flex-1" />
      {props.children}
    </View>
  );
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
