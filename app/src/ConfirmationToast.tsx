// "Archived · Undo" at the bottom of the window, for a few seconds after a change.
// A to-do made from an email, once done, offers to reply to that email.
import { effect, cleanup, Text, View } from "nsh";
import { Button as BaseButton } from "nsh/base";
import { undoLastAction, writeEmail } from "./Composer";
import { confirmation, dismissConfirmation } from "./store";

const SECONDS_SHOWN = 5;

export function ConfirmationToast() {
  effect(() => {
    if (!confirmation()) return;
    const timer = setTimeout(dismissConfirmation, SECONDS_SHOWN * 1000);
    cleanup(() => clearTimeout(timer));
  });
  return (
    <If when={confirmation()}>
      {(shown) => (
        <View class="absolute bottom-5 left-0 right-0 items-center" style={{ pointerEvents: "box-none" }}>
          <View role="alert" class="flex-row items-center gap-3 rounded-[10px] bg-toast px-4 py-2 shadow-lg">
            <Text class="text-[13px] text-toast-foreground">{shown().confirmation ?? ""}</Text>
            <If when={shown().canBeUndone}>
              <BaseButton
                onPress={() => {
                  dismissConfirmation();
                  undoLastAction();
                }}
                accessibilityHint="Ctrl or ⌘ Z"
                class="rounded-md px-1.5 py-0.5 active:opacity-60"
              >
                <Text class="text-[13px] font-semibold text-toast-foreground underline">Undo</Text>
              </BaseButton>
            </If>
            <If when={shown().replyToMessageId}>
              {(messageId) => (
                <BaseButton
                  onPress={() => {
                    dismissConfirmation();
                    writeEmail({ type: "reply", messageId: messageId(), toEveryone: false });
                  }}
                  class="rounded-md px-1.5 py-0.5 active:opacity-60"
                >
                  <Text class="text-[13px] font-semibold text-toast-foreground underline">Reply</Text>
                </BaseButton>
              )}
            </If>
          </View>
        </View>
      )}
    </If>
  );
}
