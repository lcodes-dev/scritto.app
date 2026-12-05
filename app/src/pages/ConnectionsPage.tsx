// Connections: GitHub, Jira, Linear and Todoist, whose open work comes into
// To-do. Imports go one way; each to-do opens its item in its own app.
import { openUrl, Scroll, signal, Text, View } from "nsh";
import type { ConnectionRow } from "../core-types/ConnectionRow";
import type { ServiceToAdd } from "../core-types/ServiceToAdd";
import { addConnection, connections, removeConnection, syncConnection } from "../store";
import { Button } from "../ui/Button";
import { Field } from "../ui/Field";
import { Icon, type IconName } from "../ui/Icon";
import { Card, PageColumn, PageHeader, SectionLabel } from "../ui/Layout";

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
            Bring the work assigned to you into To-do. Imports go one way: each item links to its own app, and nothing
            is written back.
          </Text>
          <If when={connections().connected.length > 0}>
            <SectionLabel text="Connected" count={connections().connected.length} />
            <View class="gap-2.5">
              <Each of={connections().connected} key={(row) => row.connectionId}>
                {(row) => <ConnectedService row={row()} />}
              </Each>
            </View>
          </If>
          <If when={connections().servicesToAdd.length > 0}>
            <SectionLabel text="Add a connection" />
            <View class="gap-2.5">
              <Each of={connections().servicesToAdd} key={(service) => service.service}>
                {(service) => <ServiceToConnect service={service()} />}
              </Each>
            </View>
          </If>
          <SectionLabel text="How it works" />
          <Card>
            <HowItWorksRow icon="sync" text="Checks every 5 minutes while Scritto is open, and when you press Sync now." />
            <HowItWorksRow icon="block" text="Tokens stay in the system keychain and go only to their service." />
            <HowItWorksRow icon="done" text="An item closed in its app is ticked off here at the next check." />
          </Card>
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

function ConnectedService(props: { row: ConnectionRow }) {
  const row = () => props.row;
  const isSyncing = signal(false);
  const syncNow = async () => {
    isSyncing.set(true);
    await syncConnection(row().connectionId);
    isSyncing.set(false);
  };
  return (
    <Card>
      <View class="flex-row items-center gap-3 px-4 py-3">
        <ServiceTile service={row().service} name={row().name} />
        <View class="flex-1 gap-px">
          <Text class="text-[14px] font-semibold text-foreground">{row().name}</Text>
          <Text class="text-[12.5px] text-muted-foreground">{row().detail}</Text>
        </View>
        <Button label={isSyncing() ? "Syncing…" : `Sync ${row().name} now`} shortLabel={isSyncing() ? "Syncing…" : "Sync now"} icon="sync" onPress={syncNow} />
        <Button
          label={`Disconnect ${row().name}`}
          shortLabel="Disconnect"
          look="quiet"
          onPress={() => removeConnection(row().connectionId)}
        />
      </View>
      <View class="flex-row items-center gap-2 border-t border-border px-4 py-2.5">
        <Icon name="todo" size={14} color="faint" />
        <Text class="flex-1 text-[13px] text-foreground">{row().imports}</Text>
        <Text class="text-xs text-muted-foreground">To-do</Text>
      </View>
      <If when={row().syncProblem}>
        <Text class="border-t border-border px-4 py-2.5 text-[12.5px] text-destructive">{row().syncProblem}</Text>
      </If>
    </Card>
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
    <Card>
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
          <View class="flex-row items-center gap-1">
            <Text class="text-[12.5px] text-muted-foreground">Make a read-only token in</Text>
            <Button
              label={`your ${service().name} settings`}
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
    </Card>
  );
}

function HowItWorksRow(props: { icon: IconName; text: string }) {
  return (
    <View class="flex-row items-center gap-2.5 border-t border-border px-4 py-2.5 first:border-t-0">
      <Icon name={props.icon} size={15} color="muted-foreground" />
      <Text class="flex-1 text-[13px] text-foreground">{props.text}</Text>
    </View>
  );
}
