// Connections: Claude Code and Codex, and GitHub, Jira, Linear and Todoist, whose
// open work comes into To-do, one line each. Imports go one way; each to-do opens
// its item in its own app.
import { openUrl, Scroll, signal, Text, View } from "nsh";
import { Button as BaseButton, Menu } from "nsh/base";
import type { ConnectionRow } from "../core-types/ConnectionRow";
import type { ServiceToAdd } from "../core-types/ServiceToAdd";
import { addConnection, claudeCodeAndCodex, connections, goToPage, removeConnection, syncConnection } from "../store";
import { Button, PopupTrigger } from "../ui/Button";
import { Field } from "../ui/Field";
import { Icon } from "../ui/Icon";
import { Card, CARD_SHADOW, PageColumn, PageHeader, SectionLabel } from "../ui/Layout";
import { MENU_POPUP_CLASS, TextMenuItem } from "../ui/TextMenuItem";

const SERVICE_COLOURS: Record<string, string> = {
  github: "#24292f",
  jira: "#1868db",
  linear: "#5e6ad2",
  todoist: "#e44332",
};

export function ConnectionsPage() {
  return (
    <View class="flex-1">
      <PageHeader title="Connections" />
      <Scroll class="flex-1">
        <PageColumn>
          <Text class="px-1 pb-1 text-[13.5px] text-muted-foreground">
            Let Claude Code and Codex help with your mail, and import work from the tools you use into To-do. Imports go
            one way for now: items come in with a link that opens them in their own app, and nothing is written back.
          </Text>
          <SectionLabel text="Connected" count={connections().connected.length + 1} />
          <Card>
            <ClaudeCodeAndCodexRow />
            <Each of={connections().connected} key={(row) => row.connectionId}>
              {(row) => <ConnectedService row={row()} />}
            </Each>
          </Card>
          <If when={connections().servicesToAdd.length > 0}>
            <SectionLabel text="Add a connection" />
            <View class="flex-row flex-wrap gap-3">
              <Each of={connections().servicesToAdd} key={(service) => service.service}>
                {(service) => <ServiceToConnect service={service()} />}
              </Each>
            </View>
          </If>
        </PageColumn>
      </Scroll>
    </View>
  );
}

function ServiceTile(props: { service: string; name: string }) {
  return (
    <View
      class="h-9 w-9 items-center justify-center rounded-[10px]"
      style={{ backgroundColor: SERVICE_COLOURS[props.service] ?? "#888888" }}
    >
      <Text class="text-[15px] font-bold text-white">{props.name.slice(0, 1)}</Text>
    </View>
  );
}

/** Claude Code and Codex, whose page has the setup, the permissions and what they made. */
function ClaudeCodeAndCodexRow() {
  const status = () => (claudeCodeAndCodex().isOn ? "on this computer" : "off");
  return (
    <BaseButton
      onPress={() => goToPage("claudeCodeAndCodex")}
      accessibilityLabel={`Claude Code and Codex, ${status()}`}
      class="flex-row items-center gap-3 px-4 py-3 hover:bg-hover"
    >
      <View class="h-9 w-9 items-center justify-center rounded-[10px] bg-foreground">
        <Icon name="terminal" size={18} color="background" />
      </View>
      <View class="flex-1 gap-px">
        <Text class="line-clamp-1 text-[13px] text-muted-foreground">
          <Text class="text-[14px] font-semibold text-foreground">Claude Code and Codex</Text>
          {`  ${status()}`}
        </Text>
        <Text class="line-clamp-1 text-[12.5px] text-muted-foreground">
          Reply drafts → Inbox, to-dos and notes → To-do, Notes · never sends mail
        </Text>
      </View>
      <Icon name="next" size={14} color="faint" />
    </BaseButton>
  );
}

/** One line on what it is and where its items go, with Sync now and Disconnect in its menu. */
function ConnectedService(props: { row: ConnectionRow }) {
  const row = () => props.row;
  return (
    <View class="flex-row items-center gap-3 border-t border-border px-4 py-3 first:border-t-0">
      <ServiceTile service={row().service} name={row().name} />
      <View class="flex-1 gap-px">
        <Text class="line-clamp-1 text-[13px] text-muted-foreground">
          <Text class="text-[14px] font-semibold text-foreground">{row().name}</Text>
          {`  ${row().detail}`}
        </Text>
        <Text class="line-clamp-1 text-[12.5px] text-muted-foreground">{`${row().imports} → To-do`}</Text>
        <If when={row().syncProblem}>
          <Text class="text-[12.5px] text-destructive">{row().syncProblem}</Text>
        </If>
      </View>
      <Menu
        popupClass={`${MENU_POPUP_CLASS} min-w-[180px]`}
        offset={4}
        align="end"
        trigger={<PopupTrigger label={`More for ${row().name}`} icon="more" hideLabel />}
      >
        <TextMenuItem label="Sync now" onSelect={() => syncConnection(row().connectionId)} />
        <TextMenuItem label="Disconnect" onSelect={() => removeConnection(row().connectionId)} />
      </Menu>
    </View>
  );
}

/** A service not connected yet: Connect opens the token form in its card. */
function ServiceToConnect(props: { service: ServiceToAdd }) {
  const service = () => props.service;
  const isOpen = signal(false);
  const token = signal("");
  const site = signal("");
  const email = signal("");
  const isChecking = signal(false);
  const problem = signal<string | null>(null);
  async function connect() {
    if (isChecking()) return;
    isChecking.set(true);
    problem.set(
      await addConnection({
        service: service().service,
        token: token(),
        serverAddress: site(),
        userName: email(),
      }),
    );
    isChecking.set(false);
  }
  return (
    <View class={`min-w-[300px] flex-1 overflow-hidden rounded-(--radius-card) border border-border bg-card ${CARD_SHADOW}`}>
      <View class="flex-row items-center gap-3 px-4 py-3">
        <ServiceTile service={service().service} name={service().name} />
        <View class="flex-1 gap-px">
          <Text class="text-[14px] font-semibold text-foreground">{service().name}</Text>
          <Text class="text-[12.5px] text-muted-foreground">{service().imports}</Text>
        </View>
        <If when={!isOpen()}>
          <Button label={`Connect ${service().name}`} shortLabel="Connect" onPress={() => isOpen.set(true)} />
        </If>
      </View>
      <If when={isOpen()}>
        <View class="gap-3 border-t border-border px-4 py-3">
          <If when={service().needsSite}>
            <Field label="Jira site" value={site()} onChange={site.set} placeholder="studio.atlassian.net" />
            <Field label="Email address" value={email()} onChange={email.set} placeholder="you@example.com" />
          </If>
          <Field label={`${service().name} token`} value={token()} onChange={token.set} masked onSubmit={connect} />
          <View class="flex-row">
            <Button
              label={`Make a token in your ${service().name} settings`}
              look="quiet"
              icon="arrow"
              onPress={() => openUrl(service().tokenPage)}
            />
          </View>
          <If when={problem()}>
            <Text class="text-[12.5px] text-destructive">{problem()}</Text>
          </If>
          <View class="flex-row justify-end gap-2">
            <Button label="Cancel" onPress={() => isOpen.set(false)} />
            <Button label={isChecking() ? "Checking…" : "Connect"} look="confirm" onPress={connect} />
          </View>
        </View>
      </If>
    </View>
  );
}
