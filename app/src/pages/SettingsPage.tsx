// Settings: the accounts, writing (signatures and rules), the theme, notifications, the
// MCP server through which AI apps on this computer can use Scritto, and the
// blocked senders. Each thing AI apps may do has its own switch, and emails
// they write only open here, for the person to send.
import { Clipboard, Scroll, Text, View } from "nsh";
import { Button as BaseButton, Switch } from "nsh/base";
import { AccountRow } from "../AccountRow";
import type { SettingSwitch } from "../core-types/SettingSwitch";
import { chooseLook, goToPage, perform, settings, sidebar, switchSetting, type Page } from "../store";
import { THEMES, type ThemeChoice } from "../themes";
import { Button } from "../ui/Button";
import { Icon, type IconName } from "../ui/Icon";
import { Card, PageColumn, PageHeader, SectionLabel } from "../ui/Layout";

export function SettingsPage() {
  const switchNamed = (setting: string) => settings().switches.find((choice) => choice.setting === setting)!;
  const mcpIsOn = () => switchNamed("mcp").isOn;
  const mcpPermissions = () => settings().switches.filter((choice) => choice.setting.startsWith("mcp_"));
  const claudeCodeCommand = () =>
    `claude mcp add --transport http scritto ${settings().mcpAddress} --header "Authorization: Bearer ${settings().mcpKey}"`;
  return (
    <View class="flex-1">
      <PageHeader title="Settings" />
      <Scroll class="flex-1">
        <PageColumn>
          <Text class="px-1 pb-1 text-[13.5px] text-muted-foreground">Everything here lives on this computer.</Text>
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
          <SectionLabel text="Writing and sorting" />
          <Card>
            <PageRow
              icon="mail"
              name="Sender addresses and signatures"
              detail="The addresses you write from, each with its own signature"
              target="senderAddresses"
            />
            <PageRow icon="rules" name="Rules" detail="What happens to mail once you have read it" target="rules" />
          </Card>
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
          </Card>
          <SectionLabel text="General" />
          <Card>
            <SwitchRow choice={switchNamed("notifications")} />
          </Card>
          <SectionLabel text="AI apps" />
          <Card>
            <SwitchRow choice={switchNamed("mcp")} />
            <If when={mcpIsOn()}>
              <View class="gap-1 border-t border-border px-4 py-3">
                <Text class="text-[12.5px] text-muted-foreground">Address</Text>
                <Text class="text-[13px] text-foreground">{settings().mcpAddress}</Text>
                <Text class="pt-1 text-[12.5px] text-muted-foreground">Key, sent as “Authorization: Bearer …”</Text>
                <Text class="text-[13px] text-foreground">{settings().mcpKey}</Text>
                <View class="flex-row gap-2 pt-2">
                  <Button label="Copy the key" onPress={() => Clipboard.writeText(settings().mcpKey)} />
                  <Button
                    label="Copy the command for Claude Code"
                    onPress={() => Clipboard.writeText(claudeCodeCommand())}
                  />
                </View>
              </View>
              <Each of={mcpPermissions()} key={(choice) => choice.setting}>
                {(choice) => <SwitchRow choice={choice()} />}
              </Each>
            </If>
          </Card>
          <Text class="px-1 pt-2 text-[12.5px] text-muted-foreground">
            AI apps reach Scritto only from this computer, only while Scritto is open, and never send an email
            themselves.
          </Text>
          <SectionLabel text="Blocked senders" />
          <Card>
            <Each of={settings().blockedSenders} key={(blocked) => blocked}>
              {(blocked) => (
                <View class="flex-row items-center gap-2.5 border-t border-border px-4 py-2.5 first:border-t-0">
                  <View class="h-7 w-7 items-center justify-center rounded-full bg-selected">
                    <Icon name="block" size={15} />
                  </View>
                  <View class="flex-1 gap-px">
                    <Text class="text-[13.5px] font-medium text-foreground">
                      {blocked().startsWith("@") ? `Everyone at ${blocked()}` : blocked()}
                    </Text>
                    <Text class="text-[12.5px] text-muted-foreground">
                      {blocked().startsWith("@") ? "Whole domain" : "One sender"}
                    </Text>
                  </View>
                  <Button label="Unblock" onPress={() => perform({ type: "unblockSender", senderOrDomain: blocked() })} />
                </View>
              )}
            </Each>
            <If when={settings().blockedSenders.length === 0}>
              <Text class="p-5 text-center text-muted-foreground">Nobody blocked.</Text>
            </If>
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

/** A row that opens a page of its own. */
function PageRow(props: { icon: IconName; name: string; detail: string; target: Page }) {
  return (
    <BaseButton
      onPress={() => goToPage(props.target)}
      accessibilityLabel={props.name}
      class="flex-row items-center gap-3 border-t border-border px-4 py-2.5 first:border-t-0 hover:bg-hover"
    >
      <Icon name={props.icon} />
      <View class="flex-1 gap-px">
        <Text class="text-[13.5px] font-medium text-foreground">{props.name}</Text>
        <Text class="text-[12.5px] text-muted-foreground">{props.detail}</Text>
      </View>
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
      class="w-[220px] grow gap-2 rounded-[12px] border border-border p-2 hover:bg-hover selected:border-primary"
      style={isChosen() ? { borderWidth: 2, padding: 7 } : undefined}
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
