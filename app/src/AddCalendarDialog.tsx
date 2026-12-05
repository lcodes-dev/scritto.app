// Adding calendars, all from one dialog: Google in the browser, iCloud,
// Fastmail and any CalDAV server with a password, or a calendar that stays on
// this computer. The calendars already added can be removed here too.
import { openUrl, signal, Text, View } from "nsh";
import { Button as BaseButton, Dialog } from "nsh/base";
import {
  addCalendarAccount,
  addCalendarOnThisComputer,
  calendar,
  removeCalendarAccount,
  removeCalendarOnThisComputer,
  signInInBrowser,
} from "./store";
import { Button } from "./ui/Button";
import { Field } from "./ui/Field";
import { Icon } from "./ui/Icon";

type Provider = "google" | "icloud" | "fastmail" | "caldav" | "local";

const PROVIDERS: { provider: Provider; name: string; detail: string }[] = [
  { provider: "google", name: "Google Calendar", detail: "Sign in with Google in your browser" },
  { provider: "icloud", name: "iCloud", detail: "With an app-specific password" },
  { provider: "fastmail", name: "Fastmail", detail: "With an app password" },
  { provider: "caldav", name: "Other CalDAV calendar", detail: "Nextcloud, Synology, your own server…" },
  { provider: "local", name: "On this computer", detail: "Kept only here, never synced" },
];

export function AddCalendarDialog(props: { isOpen: boolean; onClose: () => void }) {
  const chosenProvider = signal<Provider | null>(null);
  const close = () => {
    chosenProvider.set(null);
    props.onClose();
  };
  return (
    <Dialog
      open={props.isOpen}
      animation="fade"
      accessibilityLabel="Add a calendar"
      onOpenChange={({ open }) => {
        if (!open) close();
      }}
    >
      <View class="w-[460px] gap-3 self-center rounded-xl border border-border bg-card p-5 shadow-lg">
        <Text role="header" class="text-[15px] font-semibold text-foreground">
          Add a calendar
        </Text>
        <If when={chosenProvider()} else={<ProviderList onChoose={(provider) => chosenProvider.set(provider)} onClose={close} />}>
          {(provider) => (
            <>
              <If when={provider() === "google"}>
                <GoogleSignIn onBack={() => chosenProvider.set(null)} onDone={close} />
              </If>
              <If when={provider() === "local"}>
                <LocalCalendarForm onBack={() => chosenProvider.set(null)} onDone={close} />
              </If>
              <If when={provider() !== "google" && provider() !== "local"}>
                <PasswordForm provider={provider()} onBack={() => chosenProvider.set(null)} onDone={close} />
              </If>
            </>
          )}
        </If>
      </View>
    </Dialog>
  );
}

function ProviderList(props: { onChoose: (provider: Provider) => void; onClose: () => void }) {
  const localCalendars = () => calendar().calendars.filter((choice) => choice.isOnThisComputer);
  return (
    <View class="gap-1">
      <View class="overflow-hidden rounded-lg border border-border">
        <Each of={PROVIDERS} key={(choice) => choice.provider}>
          {(choice) => (
            <BaseButton
              onPress={() => props.onChoose(choice().provider)}
              accessibilityLabel={`${choice().name}, ${choice().detail}`}
              class="flex-row items-center gap-3 border-t border-border px-3 py-2 first:border-t-0 hover:bg-hover focus-visible:bg-selected"
            >
              <Icon name="calendar" />
              <View class="flex-1 gap-px">
                <Text class="text-[13.5px] font-semibold text-foreground">{choice().name}</Text>
                <Text class="text-[12px] text-muted-foreground">{choice().detail}</Text>
              </View>
            </BaseButton>
          )}
        </Each>
      </View>
      <If when={calendar().calendarAccounts.length > 0 || localCalendars().length > 0}>
        <Text class="px-1 pt-3 text-xs font-semibold text-faint">Added</Text>
        <Each of={calendar().calendarAccounts} key={(account) => account.calendarAccountId}>
          {(account) => (
            <AddedRow
              name={account().userName}
              removeLabel={`Remove ${account().userName} and its calendars`}
              onRemove={() => removeCalendarAccount(account().calendarAccountId)}
            />
          )}
        </Each>
        <Each of={localCalendars()} key={(choice) => choice.calendarId}>
          {(choice) => (
            <AddedRow
              name={`${choice().name} · On this computer`}
              removeLabel={`Delete ${choice().name} and its events`}
              onRemove={() => removeCalendarOnThisComputer(choice().calendarId)}
            />
          )}
        </Each>
      </If>
      <View class="flex-row justify-end pt-2">
        <Button label="Done" onPress={props.onClose} />
      </View>
    </View>
  );
}

function AddedRow(props: { name: string; removeLabel: string; onRemove: () => void }) {
  return (
    <View class="h-8 flex-row items-center gap-2 px-1">
      <Text class="line-clamp-1 flex-1 text-[13px] text-foreground">{props.name}</Text>
      <Button label="Remove" look="quiet" hint={props.removeLabel} onPress={props.onRemove} />
    </View>
  );
}

function GoogleSignIn(props: { onBack: () => void; onDone: () => void }) {
  const isWaiting = signal(false);
  const problem = signal<string | null>(null);
  async function signIn() {
    isWaiting.set(true);
    problem.set(await signInInBrowser("google-calendar", openUrl));
    isWaiting.set(false);
    if (!problem()) props.onDone();
  }
  return (
    <View class="gap-3">
      <Text class="text-[13.5px] text-foreground">
        {isWaiting()
          ? "Waiting for you to sign in to Google in your browser…"
          : "Google's sign-in page opens in your browser. Scritto never sees your password."}
      </Text>
      <Problem text={problem()} />
      <View class="flex-row justify-end gap-2 pt-2">
        <Button label="Back" onPress={props.onBack} />
        <If when={!isWaiting()}>
          <Button label="Continue in the browser" look="confirm" onPress={signIn} />
        </If>
      </View>
    </View>
  );
}

const PASSWORD_HINTS: Record<string, string> = {
  icloud: "Make an app-specific password at account.apple.com, under Sign-In and Security.",
  fastmail: "Make an app password in Fastmail under Settings, Privacy & Security, Manage app passwords, with calendar access.",
  caldav: "Your calendar server's address is often shown in its settings, under CalDAV.",
};

function PasswordForm(props: { provider: Provider; onBack: () => void; onDone: () => void }) {
  const userName = signal("");
  const password = signal("");
  const serverAddress = signal("");
  const isChecking = signal(false);
  const problem = signal<string | null>(null);
  async function add() {
    if (isChecking()) return;
    isChecking.set(true);
    problem.set(
      await addCalendarAccount({
        provider: props.provider,
        userName: userName(),
        password: password(),
        serverAddress: serverAddress(),
      }),
    );
    isChecking.set(false);
    if (!problem()) props.onDone();
  }
  return (
    <View class="gap-3">
      <If when={props.provider === "caldav"}>
        <Field label="Server address" value={serverAddress()} onChange={serverAddress.set} placeholder="https://cloud.example.com" />
      </If>
      <Field
        label={props.provider === "caldav" ? "User name" : "Email address"}
        value={userName()}
        onChange={userName.set}
        placeholder={props.provider === "caldav" ? "" : "you@example.com"}
      />
      <Field label="Password" value={password()} onChange={password.set} masked onSubmit={add} />
      <Text class="text-[12.5px] text-muted-foreground">{PASSWORD_HINTS[props.provider]}</Text>
      <Problem text={problem()} />
      <View class="flex-row justify-end gap-2 pt-2">
        <Button label="Back" onPress={props.onBack} />
        <Button label={isChecking() ? "Checking…" : "Add calendars"} look="confirm" onPress={add} />
      </View>
    </View>
  );
}

function LocalCalendarForm(props: { onBack: () => void; onDone: () => void }) {
  const name = signal("");
  const add = () => {
    if (!name().trim()) return;
    addCalendarOnThisComputer(name(), null);
    props.onDone();
  };
  return (
    <View class="gap-3">
      <Field label="Name" value={name()} onChange={name.set} placeholder="Personal" onSubmit={add} />
      <View class="flex-row justify-end gap-2 pt-2">
        <Button label="Back" onPress={props.onBack} />
        <Button label="Add calendar" look="confirm" onPress={add} />
      </View>
    </View>
  );
}

function Problem(props: { text: string | null }) {
  return (
    <If when={props.text}>
      {(text) => (
        <Text role="alert" class="text-[13px] text-destructive">
          {text()}
        </Text>
      )}
    </If>
  );
}
