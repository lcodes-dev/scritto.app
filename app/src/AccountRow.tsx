// An account in the sidebar, with what it is doing. Its menu archives it, or,
// once archived, opens its mail and exports it as an mbox file.
import { signal, Text, View } from "nsh";
import { Dialog, Menu, MenuItem } from "nsh/base";
import type { SidebarAccount } from "./core-types/SidebarAccount";
import { archiveAccount, exportAccountAsMbox, showArchivedAccount } from "./store";
import { Button } from "./ui/Button";

const MENU_ROW = "h-8 flex-row items-center rounded-md px-2 hover:bg-hover focus:bg-hover";

export function AccountRow(props: { account: SidebarAccount }) {
  const account = () => props.account;
  const isConfirmingArchive = signal(false);
  return (
    <>
      <Menu
        popupClass="min-w-[220px] rounded-xl border border-border bg-card p-1.5 shadow-lg"
        offset={4}
        trigger={
          <View
            accessibilityLabel={`${account().name}, ${account().syncStatus}`}
            class="flex-row items-start gap-2.5 rounded-(--radius) px-2.5 py-1.5 hover:bg-hover"
          >
            <View class="mt-[5px] h-2 w-2 rounded-full" style={{ backgroundColor: account().color }} />
            <View class="flex-1 gap-px">
              <Text class="line-clamp-1 text-[13px] text-sidebar-foreground">{account().name}</Text>
              <Text class={`line-clamp-2 text-[11.5px] ${account().hasSyncProblem ? "text-destructive" : "text-faint"}`}>
                {account().syncStatus}
              </Text>
            </View>
          </View>
        }
      >
        <If
          when={account().isArchived}
          else={
            <MenuItem onSelect={() => isConfirmingArchive.set(true)} class={MENU_ROW}>
              <Text class="text-[13px] text-foreground">Archive this account…</Text>
            </MenuItem>
          }
        >
          <MenuItem onSelect={() => showArchivedAccount(account().accountId)} class={MENU_ROW}>
            <Text class="text-[13px] text-foreground">Open its mail</Text>
          </MenuItem>
          <MenuItem onSelect={() => exportAccountAsMbox(account().accountId)} class={MENU_ROW}>
            <Text class="text-[13px] text-foreground">Export as mbox</Text>
          </MenuItem>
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
    </>
  );
}
