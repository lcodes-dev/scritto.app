// One bundle as a row of a card: its name, the newest senders and how much is new.
import { Text, View } from "nsh";
import { Button as BaseButton } from "nsh/base";
import type { BundleCard } from "../core-types/BundleCard";
import { showBundle } from "../store";
import { Icon } from "./Icon";

export function BundleRow(props: { card: BundleCard }) {
  const card = () => props.card;
  const countLabel = () => (card().unreadCount > 0 ? `${card().unreadCount} new` : String(card().conversationCount));
  return (
    <BaseButton
      onPress={() => showBundle(card().bundle)}
      accessibilityLabel={`${card().name}, ${countLabel()}, from ${card().senders}`}
      class="flex-row items-center gap-3 border-t border-border px-4 py-2.5 first:border-t-0 hover:bg-hover focus-visible:bg-selected"
    >
      <View class="h-8 w-8 items-center justify-center rounded-full bg-hover">
        <Icon name={card().bundle === "notifications" ? "bell" : "newsletter"} size={16} />
      </View>
      <View class="flex-1 gap-px">
        <Text class="text-[13.5px] font-semibold text-foreground">{card().name}</Text>
        <Text class="line-clamp-1 text-[12.5px] text-muted-foreground">{card().senders}</Text>
      </View>
      <View class="items-end gap-px">
        <Text class="text-xs text-faint">{card().timeLabel}</Text>
        <Text class={`text-xs ${card().unreadCount > 0 ? "font-semibold text-primary" : "text-faint"}`}>
          {countLabel()}
        </Text>
      </View>
    </BaseButton>
  );
}
