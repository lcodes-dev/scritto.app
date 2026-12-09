// The pieces every page is built from, so density, rows and labels match everywhere.
import type { JSX } from "nsh";
import { Image, Text, token, View } from "nsh";
import { Button as BaseButton, TitleBar } from "nsh/base";
import { titleBar } from "nsh/desktop";
import appLogo from "../../assets/app-icons/paper.svg";
import { goBackToPreviousPlace, previousPlace } from "../store";
import { Icon, type IconName } from "./Icon";

export const COLUMN_WIDTH = 760;

/** Big titles take the theme's heading font; themes without one keep the system font. */
export const headingFont = () => ({ fontFamily: token("font-heading") });

/** The first screens: the brand, a big greeting, what it says under it, and what Scritto promises. */
export function WelcomeHeading(props: { title: string; intro: string }) {
  return (
    <View class="gap-4 pb-4 pt-10">
      <View class="flex-row items-center gap-2">
        <Image src={appLogo} accessibilityElementsHidden style={{ width: 24, height: 24 }} />
        <Text class="text-[19px] font-semibold text-foreground" style={headingFont()}>
          Scritto
        </Text>
      </View>
      <Text role="header" class="pt-4 text-[44px] font-semibold leading-[1.1] text-foreground" style={headingFont()}>
        {props.title}
      </Text>
      <Text class="max-w-[470px] text-[15px] leading-[1.5] text-muted-foreground">{props.intro}</Text>
      <View class="flex-row gap-5">
        <WelcomePromise icon="key" text="Stays on this computer" />
        <WelcomePromise icon="sync" text="Works offline" />
        <WelcomePromise icon="verified" text="No account with us" />
      </View>
    </View>
  );
}

function WelcomePromise(props: { icon: IconName; text: string }) {
  return (
    <View class="flex-row items-center gap-1.5">
      <Icon name={props.icon} size={13} color="ok" />
      <Text class="text-[12.5px] font-medium text-ok">{props.text}</Text>
    </View>
  );
}

/** After opening a linked item: an arrow back to where it was opened from. */
export function BackToPreviousPlace() {
  return (
    <If when={previousPlace()}>
      {(place) => (
        <BaseButton
          onPress={goBackToPreviousPlace}
          accessibilityLabel={`Back to ${place().name}`}
          tooltip={`Back to ${place().name}`}
          class="-ml-1.5 mr-1 h-8 w-8 items-center justify-center rounded-(--radius) hover:bg-hover"
        >
          <Icon name="back" size={17} color="foreground" />
        </BaseButton>
      )}
    </If>
  );
}

/** The narrow centered column of the first screens. */
export function WelcomeColumn(props: { children?: JSX.Element }) {
  return <View class="w-full max-w-[548px] self-center px-6 pb-12">{props.children}</View>;
}

/** The bar at the top of a page, which is also the window's title bar: its title in the heading
 * font, a quiet line beside it, and whatever the page puts on the right. */
export function PageHeader(props: { title: string; subtitle?: JSX.Element; children?: JSX.Element }) {
  return (
    <TitleBar class="h-[56px] items-center gap-1.5 border-b border-border" style={pageHeaderPadding(20)}>
      <BackToPreviousPlace />
      <Text role="header" class="mr-2 line-clamp-1 text-[20px] font-semibold text-foreground" style={headingFont()}>
        {props.title}
      </Text>
      <If when={props.subtitle}>
        <Text class="mr-2 line-clamp-1 flex-1 text-[13px] text-muted-foreground">{props.subtitle!}</Text>
      </If>
      <If when={!props.subtitle}>
        <View class="flex-1" />
      </If>
      {props.children}
    </TitleBar>
  );
}

/** Room at each end of a page's header, and at its right for the window's own buttons on Linux
 * (on a Mac they sit over the sidebar). */
export const pageHeaderPadding = (edge: number) => ({ paddingLeft: edge, paddingRight: edge + titleBar().right });

/** The calm centered column pages show their content in. */
export function PageColumn(props: { children?: JSX.Element }) {
  return (
    <View class="w-full self-center px-6 pb-10 pt-6" style={{ maxWidth: COLUMN_WIDTH + 48 }}>
      {props.children}
    </View>
  );
}

/** The small grey label above a group of rows. */
export function SectionLabel(props: { text: string; count?: number; right?: string }) {
  return (
    <View role="header" class="flex-row items-center gap-2 px-1 pb-2 pt-6">
      <Text class="text-[13px] font-medium text-muted-foreground">{props.text}</Text>
      <If when={props.count !== undefined}>
        <Text class="text-xs text-faint">{String(props.count)}</Text>
      </If>
      <If when={props.right}>
        <Text class="flex-1 text-right text-[12.5px] text-faint">{props.right!}</Text>
      </If>
    </View>
  );
}

/** A rounded card holding rows. */
export function Card(props: { children?: JSX.Element }) {
  return <View class="overflow-hidden rounded-(--radius-card) border border-border bg-card shadow-sm">{props.children}</View>;
}

/** A card with its title in its top bar, and whatever the card puts on the right of it. */
export function TitledCard(props: { title: string; count?: number; right?: JSX.Element; children?: JSX.Element }) {
  return (
    <Card>
      <View role="header" class="h-12 flex-row items-center gap-2 border-b border-border pl-4 pr-3">
        <Text class="text-[14.5px] font-semibold text-foreground">{props.title}</Text>
        <Text class="flex-1 text-[13px] text-faint">{props.count === undefined ? "" : String(props.count)}</Text>
        {props.right}
      </View>
      {props.children}
    </Card>
  );
}

