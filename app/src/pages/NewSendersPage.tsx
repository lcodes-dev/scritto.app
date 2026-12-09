// Everyone writing for the first time, to let in or block, opened from Review on Today and in the Inbox.
import { Scroll, Text, View } from "nsh";
import { NewSenderRow } from "../NewSenderRow";
import { today } from "../store";
import { Card, PageColumn, PageHeader } from "../ui/Layout";

export function NewSendersPage() {
  return (
    <View class="flex-1">
      <PageHeader title="New senders" subtitle="Their mail waits here until you let them in" />
      <Scroll class="flex-1">
        <PageColumn>
          <If
            when={today().newSenders.length > 0}
            else={<Text class="p-8 text-center text-muted-foreground">Nobody new is waiting.</Text>}
          >
            <Card>
              <Each of={today().newSenders} key={(sender) => sender.senderAddress}>
                {(sender, index) => <NewSenderRow sender={sender()} isFirst={index() === 0} />}
              </Each>
            </Card>
          </If>
        </PageColumn>
      </Scroll>
    </View>
  );
}
