// Settings: notifications, and the MCP server through which AI apps on this
// computer can use Scritto. Each thing they may do has its own switch, and
// emails they write only open here, for the person to send.
import { Clipboard, Scroll, Text, View } from "nsh";
import { Switch } from "nsh/base";
import type { SettingSwitch } from "../core-types/SettingSwitch";
import { settings, switchSetting } from "../store";
import { Button } from "../ui/Button";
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
        </PageColumn>
      </Scroll>
    </View>
  );
}

function SwitchRow(props: { choice: SettingSwitch }) {
  return (
    <View class="flex-row items-center gap-3 border-t border-border px-4 py-2.5 first:border-t-0">
      <View class="flex-1 gap-px">
        <Text class="text-[13.5px] text-foreground">{props.choice.name}</Text>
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
