// An account in Settings, with what it is doing. Its menu archives it, or,
// once archived, opens its mail and exports it as an mbox file.
import { signal, Text, View } from "nsh";
import { Dialog, Menu } from "nsh/base";
import type { SidebarAccount } from "./core-types/SidebarAccount";
import { archiveAccount, exportAccountAsMbox, showArchivedAccount } from "./store";
import { Button, PopupTrigger } from "./ui/Button";
import { MENU_POPUP_CLASS, TextMenuItem } from "./ui/TextMenuItem";

export function AccountRow(props: { account: SidebarAccount }) {
  const account = () => props.account;
  const isConfirmingArchive = signal(false);
  return (
    <View class="flex-row items-center gap-2.5 border-t border-border px-4 py-2.5 first:border-t-0">
      <View class="mx-1 h-2 w-2 rounded-full" style={{ backgroundColor: account().color }} />
      <View class="flex-1 gap-px">
        <Text class="line-clamp-1 text-[13.5px] font-medium text-foreground">{account().emailAddress}</Text>
        <Text class={`line-clamp-2 text-[12.5px] ${account().hasSyncProblem ? "text-destructive" : "text-muted-foreground"}`}>
          {`${account().name} · ${account().syncStatus}`}
        </Text>
      </View>
      <Menu
        popupClass={`${MENU_POPUP_CLASS} min-w-[220px]`}
        offset={4}
        align="end"
        trigger={<PopupTrigger label={`More for ${account().emailAddress}`} icon="more" look="quiet" hideLabel />}
      >
        <If
          when={account().isArchived}
          else={
            <TextMenuItem label="Archive this account…" onSelect={() => isConfirmingArchive.set(true)} />
          }
        >
          <TextMenuItem label="Open its mail" onSelect={() => showArchivedAccount(account().accountId)} />
          <TextMenuItem label="Export as mbox" onSelect={() => exportAccountAsMbox(account().accountId)} />
        </If>
      </Menu>
      <Dialog
        open={isConfirmingArchive()}
        animation="fade"
        role="alertdialog"
        accessibilityLabel={`Archive ${account().name}?`}
        onOpenChange={({ open }) => isConfirmingArchive.set(open)}
      >
        <View class="w-[400px] gap-3 self-center rounded-xl border border-border bg-card p-5 shadow-lg">
          <Text role="header" class="text-[15px] font-semibold text-foreground">
            {`Archive ${account().name}?`}
          </Text>
          <Text class="text-[13.5px] text-muted-foreground">
            Scritto stops syncing it and forgets its password. Its mail stays on this computer, read-only, and leaves
            the inbox and Today. This can't be undone, but the account can be added again.
          </Text>
          <View class="flex-row justify-end gap-2 pt-2">
            <Button label="Cancel" onPress={() => isConfirmingArchive.set(false)} />
            <Button
              label="Archive"
              look="confirm"
              onPress={() => {
                isConfirmingArchive.set(false);
                archiveAccount(account().accountId);
              }}
            />
          </View>
        </View>
      </Dialog>
    </View>
  );
}
