// The email a to-do or event was made from, as a small card that opens it.
import { Text, View } from "nsh";
import { Button as BaseButton } from "nsh/base";
import type { SourceEmail } from "../core-types/SourceEmail";
import { openLinked, showConversation } from "../store";
import { Avatar } from "./Avatar";

export function SourceEmailCard(props: { email: SourceEmail }) {
  return (
    <BaseButton
      onPress={() => openLinked(() => showConversation(props.email.conversationId))}
      accessibilityLabel={`Email from ${props.email.senderName}: ${props.email.subject}`}
      accessibilityHint="Opens the email"
      class="flex-row gap-2.5 rounded-lg border border-border bg-background p-2.5 hover:bg-hover"
    >
      <Avatar name={props.email.senderName} size={28} />
      <View class="flex-1 gap-0.5">
        <View class="flex-row items-center gap-2">
          <Text class="line-clamp-1 flex-1 text-[13px] font-semibold text-foreground">
            {props.email.senderName}
          </Text>
          <Text class="text-xs text-faint">{props.email.timeLabel}</Text>
        </View>
        <Text class="line-clamp-1 text-[13px] text-foreground">
          {props.email.subject}
        </Text>
        <Text class="line-clamp-2 text-xs text-muted-foreground">
          {props.email.preview}
        </Text>
      </View>
    </BaseButton>
  );
}
