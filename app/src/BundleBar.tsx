// The bar above a newsletter or notification: which bundle its sender is in,
// moving them to another bundle or back to the inbox, and unsubscribing.
import { openUrl, Text, View } from "nsh";
import { Menu, MenuItem } from "nsh/base";
import type { ConversationScreen } from "./core-types/ConversationScreen";
import { perform, unsubscribe } from "./store";
import { Button } from "./ui/Button";
import { Icon } from "./ui/Icon";

const BUNDLE_NAMES: Record<string, string> = { newsletters: "Newsletters", notifications: "Notifications" };

export function BundleBar(props: { conversation: ConversationScreen }) {
  const shown = () => props.conversation.shownMessage;
  const where = () => (shown().bundle ? `In ${BUNDLE_NAMES[shown().bundle!]}` : "In the inbox");
  return (
    <View class="flex-row items-center gap-2 rounded-(--radius) bg-background px-3 py-1.5">
      <Icon name={shown().bundle === "notifications" ? "bell" : "newsletter"} size={15} />
      <Text class="flex-1 text-[12.5px] text-muted-foreground">
        {shown().isUnsubscribed ? `${where()} · Unsubscribed` : where()}
      </Text>
      <Menu
        popupClass="min-w-[220px] rounded-xl border border-border bg-card p-1.5 shadow-lg"
        offset={4}
        trigger={
          <View accessibilityLabel="Move this sender" class="h-7 flex-row items-center gap-1 rounded-(--radius) px-2 hover:bg-hover">
            <Text class="text-[13px] font-medium text-muted-foreground">Move sender</Text>
            <Icon name="chevronDown" size={13} color="faint" />
          </View>
        }
      >
        <Each of={Object.entries(BUNDLE_NAMES)} key={([bundle]) => bundle}>
          {(entry) => (
            <MenuItem
              onSelect={() =>
                perform({ type: "putSenderInBundle", senderAddress: shown().senderAddress, bundle: entry()[0] })
              }
              class="h-8 flex-row items-center rounded-md px-2 hover:bg-hover focus:bg-hover"
            >
              <Text class="text-[13px] text-foreground">{`To ${entry()[1]}`}</Text>
            </MenuItem>
          )}
        </Each>
        <MenuItem
          onSelect={() => perform({ type: "allowSender", senderAddress: shown().senderAddress })}
          class="h-8 flex-row items-center rounded-md px-2 hover:bg-hover focus:bg-hover"
        >
          <Text class="text-[13px] text-foreground">Keep in the inbox</Text>
        </MenuItem>
      </Menu>
      <If when={shown().canUnsubscribe}>
        <Button
          label="Unsubscribe"
          icon="leave"
          onPress={() => unsubscribe(props.conversation.conversationId, openUrl)}
        />
      </If>
    </View>
  );
}
