// An account in Settings, with what it is doing. Its menu signs in to it
// again (after a sign-in problem, or to sync an archived account again),
// archives it, removes it with its mail, or, once archived, opens its mail
// and exports it as an mbox file.
import { openUrl, signal, Text, View } from "nsh";
import { Dialog, Menu } from "nsh/base";
import type { SidebarAccount } from "./core-types/SidebarAccount";
import {
  archiveAccount,
  exportAccountAsMbox,
  pauseSyncing,
  removeAccount,
  showArchivedAccount,
  signInAgainInBrowser,
  signInAgainWithPassword,
} from "./store";
import { Button, PopupTrigger } from "./ui/Button";
import { Field } from "./ui/Field";
import { MENU_POPUP_CLASS, TextMenuItem } from "./ui/TextMenuItem";

type OpenDialog = "archive" | "remove" | "signIn" | null;

export function AccountRow(props: { account: SidebarAccount }) {
  const account = () => props.account;
  const openDialog = signal<OpenDialog>(null);
  const close = () => openDialog.set(null);
  return (
    <View class="flex-row items-center gap-2.5 border-t border-border px-4 py-2.5 first:border-t-0">
      <View class="mx-1 h-2 w-2 rounded-full" style={{ backgroundColor: account().color }} />
      <View class="flex-1 gap-px">
        <Text class="line-clamp-1 text-[13.5px] font-medium text-foreground">{account().emailAddress}</Text>
        <Text class={`line-clamp-2 text-[12.5px] ${account().hasSyncProblem ? "text-destructive" : "text-muted-foreground"}`}>
          {`${account().name} · ${account().syncStatus}`}
        </Text>
      </View>
      <If when={account().hasSyncProblem && account().signIn !== ""}>
        <Button label="Sign in again" onPress={() => openDialog.set("signIn")} />
      </If>
      <If when={account().isPaused}>
        <Button label="Resume syncing" shortLabel="Resume" onPress={() => pauseSyncing(account().accountId, false)} />
      </If>
      <Menu
        popupClass={`${MENU_POPUP_CLASS} min-w-[220px]`}
        offset={4}
        align="end"
        trigger={<PopupTrigger label={`More for ${account().emailAddress}`} icon="more" look="quiet" hideLabel />}
      >
        <If when={account().signIn !== ""}>
          <TextMenuItem label="Sign in again…" onSelect={() => openDialog.set("signIn")} />
        </If>
        <If when={!account().isArchived && account().signIn !== ""}>
          <TextMenuItem
            label={account().isPaused ? "Resume syncing" : "Pause syncing"}
            onSelect={() => pauseSyncing(account().accountId, !account().isPaused)}
          />
        </If>
        <If
          when={account().isArchived}
          else={<TextMenuItem label="Archive this account…" onSelect={() => openDialog.set("archive")} />}
        >
          <TextMenuItem label="Open its mail" onSelect={() => showArchivedAccount(account().accountId)} />
          <TextMenuItem label="Export as mbox" onSelect={() => exportAccountAsMbox(account().accountId)} />
        </If>
        <TextMenuItem label="Remove this account…" onSelect={() => openDialog.set("remove")} />
      </Menu>
      <AccountDialog
        isOpen={openDialog() === "archive"}
        onClose={close}
        title={`Archive ${account().name}?`}
        text="Scritto stops syncing it and forgets its password. Its mail stays on this computer, read-only, and leaves the inbox and Today. Sign in again to sync it again."
        confirmLabel="Archive"
        onConfirm={() => archiveAccount(account().accountId)}
      />
      <AccountDialog
        isOpen={openDialog() === "remove"}
        onClose={close}
        title={`Remove ${account().emailAddress}?`}
        text="Scritto deletes its mail, drafts and folders from this computer and forgets its password. The mail on the server stays as it is, and the account can be added again."
        confirmLabel="Remove"
        onConfirm={() => removeAccount(account().accountId)}
      />
      <Dialog
        open={openDialog() === "signIn"}
        animation="fade"
        accessibilityLabel={`Sign in to ${account().emailAddress} again`}
        onOpenChange={({ open }) => openDialog.set(open ? "signIn" : null)}
      >
        <View class="w-[420px] gap-3 self-center rounded-xl border border-border bg-card p-5 shadow-lg">
          <Text role="header" class="text-[15px] font-semibold text-foreground">
            {`Sign in to ${account().emailAddress} again`}
          </Text>
          <If when={account().signIn === "browser"} else={<PasswordSignIn account={account()} onDone={close} />}>
            <BrowserSignIn account={account()} onDone={close} />
          </If>
        </View>
      </Dialog>
    </View>
  );
}

function AccountDialog(props: {
  isOpen: boolean;
  onClose: () => void;
  title: string;
  text: string;
  confirmLabel: string;
  onConfirm: () => void;
}) {
  return (
    <Dialog
      open={props.isOpen}
      animation="fade"
      role="alertdialog"
      accessibilityLabel={props.title}
      onOpenChange={({ open }) => {
        if (!open) props.onClose();
      }}
    >
      <View class="w-[400px] gap-3 self-center rounded-xl border border-border bg-card p-5 shadow-lg">
        <Text role="header" class="text-[15px] font-semibold text-foreground">
          {props.title}
        </Text>
        <Text class="text-[13.5px] text-muted-foreground">{props.text}</Text>
        <View class="flex-row justify-end gap-2 pt-2">
          <Button label="Cancel" onPress={props.onClose} />
          <Button
            label={props.confirmLabel}
            look="confirm"
            onPress={() => {
              props.onClose();
              props.onConfirm();
            }}
          />
        </View>
      </View>
    </Dialog>
  );
}

function BrowserSignIn(props: { account: SidebarAccount; onDone: () => void }) {
  const isWaiting = signal(false);
  const problem = signal<string | null>(null);
  async function signIn() {
    isWaiting.set(true);
    problem.set(null);
    const result = await signInAgainInBrowser(props.account.accountId, openUrl);
    isWaiting.set(false);
    if (result === null) props.onDone();
    else problem.set(result);
  }
  return (
    <View class="gap-3">
      <Text class="text-[13.5px] text-muted-foreground">
        {isWaiting()
          ? "Waiting for you to sign in in your browser…"
          : "The sign-in page opens in your browser. Allow every permission Scritto asks for, or it can't read your mail."}
      </Text>
      <If when={problem()}>
        {(text) => (
          <Text role="alert" class="text-[13px] text-destructive">
            {text()}
          </Text>
        )}
      </If>
      <View class="flex-row justify-end gap-2 pt-2">
        <Button label="Cancel" onPress={props.onDone} />
        <If when={!isWaiting()}>
          <Button label="Continue in the browser" look="confirm" onPress={signIn} />
        </If>
      </View>
    </View>
  );
}

function PasswordSignIn(props: { account: SidebarAccount; onDone: () => void }) {
  const password = signal("");
  const isChecking = signal(false);
  const problem = signal<string | null>(null);
  async function save() {
    if (isChecking()) return;
    isChecking.set(true);
    problem.set(null);
    const result = await signInAgainWithPassword(props.account.accountId, password());
    isChecking.set(false);
    if (result === null) props.onDone();
    else problem.set(result);
  }
  return (
    <View class="gap-3">
      <Field label="Password" value={password()} onChange={password.set} masked onSubmit={save} />
      <Text class="text-[12.5px] text-muted-foreground">
        For iCloud, an app-specific password. For Fastmail, an API token. For Proton Mail, the password Bridge shows.
      </Text>
      <If when={problem()}>
        {(text) => (
          <Text role="alert" class="text-[13px] text-destructive">
            {text()}
          </Text>
        )}
      </If>
      <View class="flex-row justify-end gap-2 pt-2">
        <Button label="Cancel" onPress={props.onDone} />
        <Button label={isChecking() ? "Checking…" : "Sign in"} look="confirm" onPress={save} />
      </View>
    </View>
  );
}
