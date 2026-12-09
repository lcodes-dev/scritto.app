// Claude Code and Codex: they reach Scritto through `scritto-mcp` on this
// computer, do only what each account allows, and never send mail. What they
// made is listed for 30 days, to review or undo.
import { Clipboard, Scroll, signal, Text, View } from "nsh";
import { Checkbox, Switch } from "nsh/base";
import type { AccountPermissions } from "../core-types/AccountPermissions";
import type { ActivityRow } from "../core-types/ActivityRow";
import type { AiAppRow } from "../core-types/AiAppRow";
import type { AiPermission } from "../core-types/AiPermission";
import {
  addToClaudeApp,
  addToCodex,
  claudeCodeAndCodex,
  disconnectAiApps,
  reviewAiActivity,
  setAiPermission,
  setSameAiPermissionsForEveryAccount,
  switchSetting,
  undoAiActivity,
} from "../store";
import { Button } from "../ui/Button";
import { Icon } from "../ui/Icon";
import { Card, PageColumn, PageHeader, SectionLabel } from "../ui/Layout";

const PERMISSION_COLUMNS: { permission: AiPermission | null; label: string }[] = [
  { permission: "read", label: "Read" },
  { permission: "draft", label: "Drafts" },
  { permission: "plan", label: "To-dos, notes" },
  { permission: null, label: "Send" },
];

export function ClaudeCodeAndCodexPage() {
  const screen = () => claudeCodeAndCodex();
  const activityCount = () => screen().activity.reduce((count, group) => count + group.rows.length, 0);
  return (
    <View class="flex-1">
      <PageHeader title="Claude Code and Codex" />
      <Scroll class="flex-1">
        <PageColumn>
          <Text class="px-1 pb-1 text-[13.5px] text-muted-foreground">
            Ask Claude Code or Codex to handle your mail from the terminal. What they make waits here for you to review.
          </Text>
          <Card>
            <View class="flex-row items-center gap-3 px-4 py-3">
              <View class="h-9 w-9 items-center justify-center rounded-[10px] bg-foreground">
                <Icon name="terminal" size={18} color="background" />
              </View>
              <View class="flex-1 gap-px">
                <View class="flex-row items-center gap-2">
                  <Text class="text-[14px] font-semibold text-foreground">On this computer</Text>
                  <If when={screen().isOn}>
                    <Text class="rounded-full bg-hover px-2 py-px text-[11.5px] text-muted-foreground">● Running</Text>
                  </If>
                </View>
                <Text class="text-[12.5px] text-muted-foreground">
                  {["scritto-mcp · only this computer can reach it", screen().onSinceLabel].filter(Boolean).join(" · ")}
                </Text>
              </View>
              <OnOffSwitch label="On this computer" isOn={screen().isOn} onChange={(isOn) => switchSetting("mcp", isOn)} />
            </View>
            <Each of={screen().apps} key={(app) => app.name}>
              {(app) => <AppRow app={app()} />}
            </Each>
            <DesktopAppRow
              name="Claude app"
              detail="The desktop app, on its own settings"
              buttonLabel="Add to the Claude app"
              addedNote="Added. Quit and reopen the Claude app, then ask it: “Draft a reply to Marco about the Q4 budget”"
              add={addToClaudeApp}
            />
          </Card>

          <SectionLabel text="What they can do" />
          <Card>
            <View class="flex-row items-center gap-3 px-4 py-2.5">
              <View class="flex-1 gap-px">
                <Text class="text-[13.5px] font-medium text-foreground">Same for every account</Text>
                <Text class="text-[12.5px] text-muted-foreground">Turn on to give all accounts one set of permissions</Text>
              </View>
              <OnOffSwitch
                label="Same for every account"
                isOn={screen().sameForEveryAccount}
                onChange={setSameAiPermissionsForEveryAccount}
              />
            </View>
            <View class="flex-row items-center border-t border-border px-4 py-2">
              <Text class="flex-1 text-[12.5px] text-muted-foreground">Account</Text>
              <Each of={PERMISSION_COLUMNS} key={(column) => column.label}>
                {(column) => <Text class="w-[88px] text-center text-[12.5px] text-muted-foreground">{column().label}</Text>}
              </Each>
            </View>
            <Each of={screen().accounts} key={(account) => account.accountId}>
              {(account) => <AccountPermissionsRow account={account()} />}
            </Each>
            <Text class="border-t border-border px-4 py-2.5 text-[12.5px] text-muted-foreground">
              Send is off everywhere, so nothing goes out until you press Send.
            </Text>
            <View class="flex-row items-center gap-3 border-t border-border px-4 py-2.5">
              <View class="flex-1 gap-px">
                <Text class="text-[13.5px] font-medium text-foreground">Read to-dos and notes</Text>
                <Text class="text-[12.5px] text-muted-foreground">Shared across all accounts, with the calendar</Text>
              </View>
              <OnOffSwitch
                label="Read to-dos and notes"
                isOn={screen().canReadTodosAndNotes}
                onChange={(isOn) => switchSetting("ai_read_plans", isOn)}
              />
            </View>
          </Card>

          <SectionLabel text="Activity" count={activityCount()} />
          <Card>
            <Each of={screen().activity} key={(group) => group.title}>
              {(group) => (
                <View class="border-t border-border first:border-t-0">
                  <Text class="px-4 pb-1 pt-2.5 text-[12.5px] font-semibold text-muted-foreground">{group().title}</Text>
                  <Each of={group().rows} key={(row) => row.activityId}>
                    {(row) => <ActivityLine row={row()} />}
                  </Each>
                </View>
              )}
            </Each>
            <If when={screen().activity.length === 0}>
              <Text class="px-4 py-3 text-[13px] text-muted-foreground">Nothing yet.</Text>
            </If>
            <View class="flex-row items-center gap-2 border-t border-border bg-hover px-4 py-2.5">
              <Icon name="later" size={14} color="faint" />
              <Text class="text-[12.5px] text-muted-foreground">Kept for 30 days on this computer.</Text>
            </View>
          </Card>

          <View class="pt-6">
            <Card>
              <View class="flex-row items-center gap-3 px-4 py-3">
                <View class="flex-1 gap-px">
                  <Text class="text-[13.5px] font-medium text-foreground">Disconnect Claude Code and Codex</Text>
                  <Text class="text-[12.5px] text-muted-foreground">
                    Stops the server and forgets both. Drafts, to-dos and notes they made stay. Set up again any time with
                    the commands above.
                  </Text>
                </View>
                <Button label="Disconnect" look="danger" onPress={disconnectAiApps} />
              </View>
            </Card>
          </View>
        </PageColumn>
      </Scroll>
    </View>
  );
}

/** Claude Code or Codex: when it was last used, and the command that sets it up. Codex's app, CLI and
 * IDE extension share one setup, so Codex can also be added with one press. */
function AppRow(props: { app: AiAppRow }) {
  const app = () => props.app;
  const showsCommand = signal(false);
  return (
    <View class="gap-2 border-t border-border px-4 py-2.5">
      <View class="flex-row items-center gap-3">
        <View class="h-7 w-7 items-center justify-center rounded-[8px] border border-border">
          <Icon name="terminal" size={14} />
        </View>
        <View class="flex-1 gap-px">
          <Text class="text-[13.5px] font-medium text-foreground">{app().name === "Codex" ? "Codex app, CLI and IDE" : app().name}</Text>
          <Text class="text-[12.5px] text-muted-foreground">{app().detail}</Text>
        </View>
        <Button
          label={`Setup command for ${app().name}`}
          shortLabel="Setup command"
          look="quiet"
          icon="chevronDown"
          onPress={() => showsCommand.set(!showsCommand())}
        />
        <If when={app().name === "Codex"}>
          <AddButton label="Add to Codex" add={addToCodex} addedNote="Added. Reopen Codex to use it." />
        </If>
      </View>
      <If when={showsCommand()}>
        <View class="ml-10 gap-1.5">
          <View class="flex-row items-center gap-2 rounded-(--radius) border border-border bg-hover py-1 pl-3 pr-1">
            <View selectable class="flex-1">
              <Text class="font-mono text-[12.5px] text-foreground">{`$ ${app().setupCommand}`}</Text>
            </View>
            <CopyButton text={app().setupCommand} />
          </View>
          <Text class="text-[12.5px] text-muted-foreground">
            Run it in any terminal, then ask: “Draft a reply to Marco about the Q4 budget”
          </Text>
        </View>
      </If>
    </View>
  );
}

/** A desktop app Scritto adds itself to with one press. */
function DesktopAppRow(props: { name: string; detail: string; buttonLabel: string; addedNote: string; add: () => Promise<string | null> }) {
  return (
    <View class="flex-row items-center gap-3 border-t border-border px-4 py-2.5">
      <View class="h-7 w-7 items-center justify-center rounded-[8px] border border-border">
        <Icon name="sparkle" size={14} />
      </View>
      <View class="flex-1 gap-px">
        <Text class="text-[13.5px] font-medium text-foreground">{props.name}</Text>
        <Text class="text-[12.5px] text-muted-foreground">{props.detail}</Text>
      </View>
      <AddButton label={props.buttonLabel} add={props.add} addedNote={props.addedNote} />
    </View>
  );
}

/** Adds Scritto to an app's settings, then says what to do next, or what went wrong. */
function AddButton(props: { label: string; add: () => Promise<string | null>; addedNote: string }) {
  const outcome = signal<string | null>(null);
  return (
    <View class="items-end gap-1">
      <Button
        label={props.label}
        onPress={async () => {
          const problem = await props.add();
          outcome.set(problem ?? props.addedNote);
        }}
      />
      <If when={outcome()}>
        {(text) => <Text class="max-w-[300px] text-right text-[12px] text-muted-foreground">{text()}</Text>}
      </If>
    </View>
  );
}

/** Copies the text, and says whether it worked. */
function CopyButton(props: { text: string }) {
  const result = signal<"copied" | "failed" | null>(null);
  return (
    <Button
      label={result() === "copied" ? "Copied" : result() === "failed" ? "Couldn't copy" : "Copy"}
      icon={result() === "copied" ? "done" : undefined}
      onPress={async () => {
        const written = await Clipboard.writeText(props.text).catch(() => "failed" as const);
        result.set(written === "failed" ? "failed" : "copied");
        setTimeout(() => result.set(null), 2000);
      }}
    />
  );
}

function AccountPermissionsRow(props: { account: AccountPermissions }) {
  const account = () => props.account;
  const isAllowed = (permission: AiPermission | null) =>
    permission === "read" ? account().canRead : permission === "draft" ? account().canDraft : permission === "plan" ? account().canPlan : false;
  return (
    <View class="flex-row items-center border-t border-border px-4 py-2">
      <View class="flex-1 flex-row items-center gap-2.5">
        <View class="h-2 w-2 rounded-full" style={{ backgroundColor: account().color }} />
        <Text class={`line-clamp-1 text-[13.5px] ${account().isArchived ? "text-muted-foreground" : "text-foreground"}`}>
          {account().emailAddress}
        </Text>
      </View>
      <Each of={PERMISSION_COLUMNS} key={(column) => column.label}>
        {(column) => (
          <View class="w-[88px] items-center">
            <Checkbox
              checked={isAllowed(column().permission)}
              disabled={column().permission === null}
              onChange={({ checked }) => setAiPermission(account().accountId, column().permission!, checked)}
              accessibilityLabel={`${column().label} for ${account().emailAddress}`}
              class="h-6 w-6 items-center justify-center"
              indicatorClass="h-4 w-4 items-center justify-center rounded-[4px] border-[1.5px] border-border checked:border-primary checked:bg-primary disabled:opacity-50"
              indicator={isAllowed(column().permission) ? <Icon name="done" size={11} color="primary-foreground" /> : undefined}
            />
          </View>
        )}
      </Each>
    </View>
  );
}

/** "Drafted a reply to Marco Rossi", with Review and Undo while it is still there. */
function ActivityLine(props: { row: ActivityRow }) {
  const row = () => props.row;
  const canUndo = () => !row().isUndone && row().stillExists;
  return (
    <View class="flex-row items-center gap-3 px-4 py-2">
      <View class="flex-1 gap-px">
        <Text class={`text-[13.5px] ${row().isUndone ? "text-faint line-through" : "text-foreground"}`}>{row().summary}</Text>
        <Text class="line-clamp-1 text-[12.5px] text-muted-foreground">{row().detail}</Text>
      </View>
      <If when={canUndo()}>
        <If when={row().madeKind === "draft" && row().conversationId}>
          <Button label={`Review: ${row().summary}`} shortLabel="Review" onPress={() => reviewAiActivity(row())} />
        </If>
        <If when={row().madeKind !== "draft"}>
          <Button label={`Open: ${row().summary}`} shortLabel="Open" look="quiet" onPress={() => reviewAiActivity(row())} />
        </If>
        <Button label={`Undo: ${row().summary}`} shortLabel="Undo" look="quiet" onPress={() => undoAiActivity(row().activityId)} />
      </If>
    </View>
  );
}

function OnOffSwitch(props: { label: string; isOn: boolean; onChange: (isOn: boolean) => void }) {
  return (
    <Switch
      checked={props.isOn}
      onChange={({ checked }) => props.onChange(checked)}
      accessibilityLabel={props.label}
      trackClass="h-5 w-9 justify-center rounded-full bg-border px-0.5 checked:bg-primary"
      thumbClass="h-4 w-4 rounded-full bg-white shadow-sm checked:translate-x-4"
    />
  );
}
