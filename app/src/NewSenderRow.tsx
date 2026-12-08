// Someone writing for the first time, on Today and at the top of the Inbox: let them in, or hide all their mail.
import { Text, View } from "nsh";
import { Button as BaseButton, Menu } from "nsh/base";
import type { NewSender } from "./core-types/NewSender";
import { perform, showConversation } from "./store";
import { Avatar } from "./ui/Avatar";
import { Button, PopupTrigger } from "./ui/Button";
import { MENU_POPUP_CLASS, TextMenuItem } from "./ui/TextMenuItem";

export function NewSenderRow(props: { sender: NewSender; isFirst: boolean }) {
  const senderAddress = () => props.sender.senderAddress;
  const domain = () => senderAddress().split("@")[1];
  return (
    <View class={`flex-row items-center gap-2.5 px-4 py-[7px] hover:bg-hover ${props.isFirst ? "" : "border-t border-border"}`}>
      <Avatar name={props.sender.senderName} />
      <BaseButton
        onPress={() => showConversation(props.sender.conversationId)}
        accessibilityLabel={`${props.sender.senderName} at ${domain()}, ${props.sender.subject}`}
        class="flex-1 gap-px rounded-md"
      >
        <View class="flex-row items-center gap-2">
          <Text class="line-clamp-1 text-[13.5px] font-semibold text-foreground">{props.sender.senderName}</Text>
          <Text class="line-clamp-1 text-[12.5px] text-muted-foreground">@{domain()}</Text>
        </View>
        <View class="flex-row items-center gap-2">
          <If when={props.sender.tag}>
            <Text class="rounded-[5px] bg-ok-soft px-1.5 text-xs text-ok">{props.sender.tag}</Text>
          </If>
          <Text class="line-clamp-1 flex-1 text-[12.5px] text-muted-foreground">
            <Text class="font-medium text-foreground">{props.sender.subject}</Text>
            {props.sender.preview ? ` · ${props.sender.preview}` : ""}
          </Text>
        </View>
      </BaseButton>
      <Button label="Allow" icon="done" look="primary" onPress={() => perform({ type: "allowSender", senderAddress: senderAddress() })} />
      <Button
        label="Block"
        icon="block"
        hint={`Hides all mail from ${senderAddress()}`}
        onPress={() => perform({ type: "blockSender", senderAddress: senderAddress() })}
      />
      <Menu
        popupClass={`${MENU_POPUP_CLASS} min-w-[200px]`}
        offset={4}
        trigger={<PopupTrigger label={`More ways to block ${props.sender.senderName}`} icon="chevronDown" hideLabel />}
      >
        <TextMenuItem
          label={`Block everyone at ${domain()}`}
          onSelect={() => perform({ type: "blockSendersDomain", senderAddress: senderAddress() })}
        />
      </Menu>
    </View>
  );
}
