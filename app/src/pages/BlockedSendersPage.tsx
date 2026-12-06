// The senders and domains the person blocked: their mail stays hidden until unblocked.
import { Scroll, Text, View } from "nsh";
import { perform, settings } from "../store";
import { Button } from "../ui/Button";
import { Icon } from "../ui/Icon";
import { Card, PageColumn, PageHeader } from "../ui/Layout";

export function BlockedSendersPage() {
  return (
    <View class="flex-1">
      <PageHeader title="Blocked senders" />
      <Scroll class="flex-1">
        <PageColumn>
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
