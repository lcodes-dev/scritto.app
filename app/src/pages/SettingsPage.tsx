// Settings: the theme, the accounts, notifications and signatures, and filtering
// (new senders, rules, blocked senders).
import { Image, Scroll, Text, View } from "nsh";
import greenIcon from "../../assets/app-icons/green.svg";
import paperIcon from "../../assets/app-icons/paper.svg";
import plumIcon from "../../assets/app-icons/plum.svg";
import { Button as BaseButton, Switch } from "nsh/base";
import { AccountRow } from "../AccountRow";
import type { SettingSwitch } from "../core-types/SettingSwitch";
import { chooseAppIcon, chooseLook, goToPage, settings, sidebar, switchSetting, type Page } from "../store";
import { THEMES, type ThemeChoice } from "../themes";
import { Button } from "../ui/Button";
import { Icon } from "../ui/Icon";
import { Card, PageColumn, PageHeader, SectionLabel } from "../ui/Layout";

export function SettingsPage() {
  const switchNamed = (setting: string) => settings().switches.find((choice) => choice.setting === setting)!;
  return (
    <View class="flex-1">
      <PageHeader title="Settings" />
      <Scroll class="flex-1">
        <PageColumn>
          <Text class="px-1 pb-1 text-[13.5px] text-muted-foreground">Everything here lives on this computer.</Text>
          <SectionLabel text="Appearance" />
          <Card>
            <View class="flex-row flex-wrap gap-2.5 p-3.5">
              <Each of={THEMES} key={(theme) => theme.id}>
                {(theme) => <ThemeCard theme={theme()} />}
              </Each>
            </View>
            <View class="flex-row items-center gap-3 border-t border-border px-4 py-2.5">
              <View class="flex-1 gap-px">
                <Text class="text-[13.5px] font-medium text-foreground">Light or dark</Text>
                <Text class="text-[12.5px] text-muted-foreground">Auto follows your system</Text>
              </View>
              <View class="flex-row rounded-(--radius) border border-border bg-card p-0.5">
                <AppearanceToggle label="Auto" appearance="auto" />
                <AppearanceToggle label="Light" appearance="light" />
                <AppearanceToggle label="Dark" appearance="dark" />
              </View>
            </View>
            <View class="flex-row items-center gap-3 border-t border-border px-4 py-2.5">
              <View class="flex-1 gap-px">
                <Text class="text-[13.5px] font-medium text-foreground">App icon</Text>
                <Text class="text-[12.5px] text-muted-foreground">In the Dock or your app list</Text>
              </View>
              <Each of={APP_ICONS} key={(appIcon) => appIcon.id}>
                {(appIcon) => <AppIconChoice appIcon={appIcon()} />}
              </Each>
            </View>
          </Card>
          <SectionLabel text="Accounts" />
          <Card>
            <Each of={sidebar().accounts} key={(account) => account.accountId}>
              {(account) => <AccountRow account={account()} />}
            </Each>
            <View class="border-t border-border px-4 py-2.5 first:border-t-0">
              <View class="flex-row">
                <Button label="Add account" icon="add" onPress={() => goToPage("addAccount")} />
              </View>
            </View>
          </Card>
          <SectionLabel text="Connections" />
          <Card>
            <PageRow
              name="Connections"
              detail="Issues from GitHub, Jira, Linear and Todoist as to-dos; Claude Code and Codex"
              target="connections"
            />
          </Card>
          <SectionLabel text="General" />
          <Card>
            <SwitchRow choice={switchNamed("notifications")} />
            <PageRow
              name="Sender addresses and signatures"
              detail="The addresses you write from, each with its own signature"
              target="senderAddresses"
            />
          </Card>
          <SectionLabel text="Filtering" />
          <Card>
            <SwitchRow choice={switchNamed("hold_new_senders")} />
            <View class="flex-row items-center gap-3 border-t border-border px-4 py-2.5">
              <View class="flex-1 gap-px">
                <Text class="text-[13.5px] font-medium text-foreground">Newsletters and notifications</Text>
                <Text class="text-[12.5px] text-muted-foreground">
                  Sorted into bundles by a small model that runs on this computer, in most languages
                </Text>
              </View>
              <Text class="text-[12.5px] text-muted-foreground">{settings().bundleModelStatus}</Text>
            </View>
            <PageRow name="Rules" summary={countLabel(settings().ruleCount, "rule", "rules")} target="rules" />
            <PageRow name="Blocked senders" summary={blockedSummary()} target="blockedSenders" />
          </Card>
        </PageColumn>
      </Scroll>
    </View>
  );
}

function SwitchRow(props: { choice: SettingSwitch }) {
  return (
    <View class="flex-row items-center gap-3 border-t border-border px-4 py-2.5 first:border-t-0">
      <View class="flex-1 gap-px">
        <Text class="text-[13.5px] font-medium text-foreground">{props.choice.name}</Text>
        <Text class="text-[12.5px] text-muted-foreground">{props.choice.detail}</Text>
      </View>
      <Switch
        checked={props.choice.isOn}
        onChange={({ checked }) => switchSetting(props.choice.setting, checked)}
        accessibilityLabel={props.choice.name}
        trackClass="h-5 w-9 justify-center rounded-full bg-border px-0.5 checked:bg-primary"
        thumbClass="h-4 w-4 rounded-full bg-white shadow-sm checked:translate-x-4"
      />
    </View>
  );
}

const countLabel = (count: number, one: string, many: string) => (count === 1 ? `1 ${one}` : `${count} ${many}`);

/** "1 domain, 2 senders" or "None". */
function blockedSummary() {
  const domains = settings().blockedSenders.filter((blocked) => blocked.startsWith("@")).length;
  const senders = settings().blockedSenders.length - domains;
  const parts = [domains ? countLabel(domains, "domain", "domains") : "", senders ? countLabel(senders, "sender", "senders") : ""];
  return parts.filter(Boolean).join(", ") || "None";
}

/** A row that opens a page of its own, with what it holds on the right. */
function PageRow(props: { name: string; detail?: string; summary?: string; target: Page }) {
  return (
    <BaseButton
      onPress={() => goToPage(props.target)}
      accessibilityLabel={props.summary ? `${props.name}, ${props.summary}` : props.name}
      class="flex-row items-center gap-3 border-t border-border px-4 py-2.5 first:border-t-0 hover:bg-hover"
    >
      <View class="flex-1 gap-px">
        <Text class="text-[13.5px] font-medium text-foreground">{props.name}</Text>
        <If when={props.detail}>
          <Text class="text-[12.5px] text-muted-foreground">{props.detail!}</Text>
        </If>
      </View>
      <If when={props.summary}>
        <Text class="text-[12.5px] text-muted-foreground">{props.summary!}</Text>
      </If>
      <Icon name="next" size={14} color="faint" />
    </BaseButton>
  );
}

/** A theme to choose: a small picture of it (sidebar, accent and page), its name and what it is like. */
function ThemeCard(props: { theme: ThemeChoice }) {
  const isChosen = () => settings().theme === props.theme.id;
  const [page, accent, sidebar] = props.theme.swatches;
  return (
    <BaseButton
      onPress={() => chooseLook(props.theme.id, settings().appearance)}
      selected={isChosen()}
      accessibilityLabel={`${props.theme.name} theme`}
      class="w-[220px] grow gap-2 rounded-[12px] border border-border p-2 hover:bg-hover selected:border-2 selected:border-primary selected:p-[7px]"
    >
      <View class="h-[58px] flex-row overflow-hidden rounded-[8px] border border-border" style={{ backgroundColor: page }}>
        <View class="w-[34%] gap-1 p-1.5" style={{ backgroundColor: sidebar }}>
          <View class="h-1.5 w-4/5 rounded-full" style={{ backgroundColor: accent }} />
          <View class="h-1.5 w-3/5 rounded-full bg-[#8C8C8C55]" />
          <View class="h-1.5 w-3/4 rounded-full bg-[#8C8C8C55]" />
        </View>
        <View class="flex-1 gap-1 p-2">
          <View class="h-2 w-1/2 rounded-full bg-[#8C8C8C88]" />
          <View class="h-1.5 w-4/5 rounded-full bg-[#8C8C8C55]" />
          <View class="h-1.5 w-2/3 rounded-full bg-[#8C8C8C55]" />
        </View>
      </View>
      <View class="gap-px px-0.5">
        <Text class="text-[13px] font-semibold text-foreground">{props.theme.name}</Text>
        <Text class="text-[11.5px] text-muted-foreground">{props.theme.description}</Text>
      </View>
    </BaseButton>
  );
}

const APP_ICONS = [
  { id: "paper", name: "Paper", picture: paperIcon },
  { id: "plum", name: "Plum", picture: plumIcon },
  { id: "green", name: "Green", picture: greenIcon },
];

function AppIconChoice(props: { appIcon: (typeof APP_ICONS)[number] }) {
  return (
    <BaseButton
      onPress={() => chooseAppIcon(props.appIcon.id)}
      selected={settings().appIcon === props.appIcon.id}
      accessibilityLabel={`${props.appIcon.name} app icon`}
      class="rounded-[12px] border-2 border-transparent p-0.5 hover:bg-hover selected:border-primary"
    >
      <Image src={props.appIcon.picture} accessibilityElementsHidden style={{ width: 40, height: 40 }} />
    </BaseButton>
  );
}

function AppearanceToggle(props: { label: string; appearance: string }) {
  const isChosen = () => settings().appearance === props.appearance;
  return (
    <BaseButton
      onPress={() => chooseLook(settings().theme, props.appearance)}
      selected={isChosen()}
      accessibilityLabel={`${props.label} appearance`}
      class="h-6 justify-center rounded-md px-2.5 hover:bg-hover selected:bg-selected"
    >
      <Text class={`text-[12.5px] text-foreground ${isChosen() ? "font-semibold" : ""}`}>{props.label}</Text>
    </BaseButton>
  );
}
