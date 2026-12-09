// New senders, one at a time: who they are, their first email, and Block (B) or Allow (A).
// The rest wait below; ⌘Z takes the last choice back.
import { signal, Scroll, Text, View } from "nsh";
import { Button as BaseButton } from "nsh/base";
import type { NewSender } from "../core-types/NewSender";
import { perform, showConversation, today } from "../store";
import { Avatar } from "../ui/Avatar";
import { Button } from "../ui/Button";
import { Card, PageColumn, PageHeader } from "../ui/Layout";

/** How many senders were let in or blocked since the page opened, for "2 of 4". */
const sendersDecided = signal(0);

export function allowFirstNewSender() {
  const sender = today().newSenders[0];
  if (!sender) return;
  perform({ type: "allowSender", senderAddress: sender.senderAddress });
  sendersDecided.set(sendersDecided() + 1);
}

export function blockFirstNewSender() {
  const sender = today().newSenders[0];
  if (!sender) return;
  perform({ type: "blockSender", senderAddress: sender.senderAddress });
  sendersDecided.set(sendersDecided() + 1);
}

export function NewSendersPage() {
  sendersDecided.set(0);
  const total = () => sendersDecided() + today().newSenders.length;
  return (
    <View class="flex-1">
      <PageHeader
        title="New senders"
        subtitle={today().newSenders.length > 0 ? `${sendersDecided() + 1} of ${total()}` : undefined}
      />
      <Scroll class="flex-1">
        <PageColumn>
          <If
            when={today().newSenders[0]}
            else={<Text class="p-8 text-center text-muted-foreground">Nobody new is waiting. All clear.</Text>}
          >
            {(sender) => (
              <>
                <View class="mb-4 h-1 overflow-hidden rounded-full bg-border">
                  <View class="h-1 rounded-full bg-primary" style={{ width: `${(100 * sendersDecided()) / total()}%` }} />
                </View>
                <SenderToDecide sender={sender()} />
              </>
            )}
          </If>
          <If when={today().newSenders.length > 1}>
            <Text role="header" class="px-1 pb-2 pt-6 text-[14px] font-semibold text-foreground">
              Up next
            </Text>
            <Card>
              <Each of={today().newSenders.slice(1)} key={(sender) => sender.senderAddress}>
                {(sender) => (
                  <View class="flex-row items-center gap-3 border-b border-border px-4 py-2.5 last:border-b-0">
                    <Avatar name={sender().senderName} size={24} />
                    <Text class="line-clamp-1 flex-1 text-[13px] text-foreground">
                      {sender().senderName}
                      <Text class="text-muted-foreground">{`  ${sender().subject}`}</Text>
                    </Text>
                    <Text class="text-xs text-faint">{sender().timeLabel}</Text>
                  </View>
                )}
              </Each>
            </Card>
          </If>
        </PageColumn>
      </Scroll>
    </View>
  );
}

function SenderToDecide(props: { sender: NewSender }) {
  const domain = () => props.sender.senderAddress.split("@")[1];
  return (
    <Card>
      <View class="flex-row items-center gap-3.5 border-b border-border px-5 py-4">
        <Avatar name={props.sender.senderName} size={40} />
        <View class="flex-1 gap-0.5">
          <Text class="text-[17px] font-semibold text-foreground">{props.sender.senderName}</Text>
          <Text class="text-[12.5px] text-muted-foreground">{props.sender.senderAddress}</Text>
        </View>
        <If when={props.sender.tag}>
          <Text class="rounded-[5px] bg-ok-soft px-2 py-0.5 text-xs text-ok">{props.sender.tag}</Text>
        </If>
      </View>
      <BaseButton
        onPress={() => showConversation(props.sender.conversationId)}
        accessibilityLabel={`Read ${props.sender.subject}`}
        class="gap-1 px-5 py-4 hover:bg-hover"
      >
        <View class="flex-row items-center gap-2">
          <Text class="flex-1 text-[14px] font-medium text-foreground">{props.sender.subject}</Text>
          <Text class="text-xs text-faint">{props.sender.timeLabel}</Text>
        </View>
        <Text class="line-clamp-3 text-[13px] leading-5 text-muted-foreground">{props.sender.preview}</Text>
      </BaseButton>
      <View class="flex-row items-center gap-2 border-t border-border px-5 py-3">
        <Button
          label={`Block everyone at ${domain()}`}
          shortLabel={`Block @${domain()}`}
          look="quiet"
          onPress={() => {
            perform({ type: "blockSendersDomain", senderAddress: props.sender.senderAddress });
            sendersDecided.set(sendersDecided() + 1);
          }}
        />
        <View class="flex-1" />
        <Button label="Block" icon="block" hint="B · hides all their mail" onPress={blockFirstNewSender} />
        <Button label="Allow" icon="done" look="primary" hint="A · their mail goes to the inbox" onPress={allowFirstNewSender} />
      </View>
    </Card>
  );
}
