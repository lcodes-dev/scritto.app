// The addresses each account sends from, with the name people see and the
// signature that goes under every email from that address.
import { Scroll, signal, Text, View } from "nsh";
import { Input } from "nsh/base";
import type { AccountSenderAddresses } from "../core-types/AccountSenderAddresses";
import type { SenderAddress } from "../core-types/SenderAddress";
import { addSenderAddress, removeSenderAddress, saveSenderAddress, senderAddresses } from "../store";
import { Button } from "../ui/Button";
import { Card, PageColumn, PageHeader, SectionLabel } from "../ui/Layout";

export function SenderAddressesPage() {
  return (
    <View class="flex-1">
      <PageHeader title="Addresses and signatures" />
      <Scroll class="flex-1">
        <PageColumn>
          <Each of={senderAddresses().accounts} key={(account) => account.accountId}>
            {(account) => <AccountAddresses account={account()} />}
          </Each>
        </PageColumn>
      </Scroll>
    </View>
  );
}

function AccountAddresses(props: { account: AccountSenderAddresses }) {
  const newAddress = signal("");
  const problem = signal<string | null>(null);
  const add = () => {
    problem.set(addSenderAddress(props.account.accountId, newAddress()));
    if (!problem()) newAddress.set("");
  };
  return (
    <View>
      <SectionLabel text={props.account.accountName} />
      <Card>
        <Each of={props.account.senderAddresses} key={(address) => address.id}>
          {(address, index) => <SenderAddressForm address={address()} isAccountsOwn={index() === 0} />}
        </Each>
        <View class="flex-row items-center gap-2 border-t border-border px-4 py-2.5">
          <Input
            value={newAddress()}
            onChange={({ value }) => newAddress.set(value)}
            onSubmit={add}
            placeholder="Another address this account can send from"
            accessibilityLabel={`New sender address for ${props.account.accountName}`}
            class="h-8 flex-1 rounded-(--radius) border border-border bg-background px-2 text-[13px] text-foreground placeholder:text-faint"
          />
          <Button label="Add address" onPress={add} />
        </View>
        <If when={problem()}>
          {(text) => (
            <Text role="alert" class="px-4 pb-2.5 text-[13px] text-destructive">
              {text()}
            </Text>
          )}
        </If>
      </Card>
    </View>
  );
}

/** The account's own address can't be removed. */
function SenderAddressForm(props: { address: SenderAddress; isAccountsOwn: boolean }) {
  const displayName = signal(props.address.displayName);
  const signature = signal(props.address.signature);
  const hasChanges = () => displayName() !== props.address.displayName || signature() !== props.address.signature;
  return (
    <View class="gap-2 border-t border-border px-4 py-3 first:border-t-0">
      <Text class="text-[13.5px] font-semibold text-foreground">{props.address.emailAddress}</Text>
      <Input
        value={displayName()}
        onChange={({ value }) => displayName.set(value)}
        placeholder="Your name, as people see it"
        accessibilityLabel={`Name for ${props.address.emailAddress}`}
        class="h-8 rounded-(--radius) border border-border bg-background px-2 text-[13px] text-foreground placeholder:text-faint"
      />
      <Input
        value={signature()}
        onChange={({ value }) => signature.set(value)}
        multiline
        placeholder="Signature"
        accessibilityLabel={`Signature for ${props.address.emailAddress}`}
        class="min-h-16 rounded-(--radius) border border-border bg-background px-2 py-1.5 text-[13px] text-foreground placeholder:text-faint"
      />
      <View class="flex-row justify-end gap-2">
        <If when={!props.isAccountsOwn}>
          <Button label="Remove" look="quiet" onPress={() => removeSenderAddress(props.address.id)} />
        </If>
        <If when={hasChanges()}>
          <Button
            label="Save"
            look="confirm"
            onPress={() =>
              saveSenderAddress({ ...props.address, displayName: displayName(), signature: signature() })
            }
          />
        </If>
      </View>
    </View>
  );
}
