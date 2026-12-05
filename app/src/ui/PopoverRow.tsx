// The rows, lines and box of the small choice popovers on chips.
import { Text, View } from "nsh";
import { Button as BaseButton } from "nsh/base";

export const POPOVER_CLASS = "w-[290px] gap-0.5 rounded-xl border border-border bg-card p-1.5 shadow-lg";

export function PopoverRow(props: { name: string; detail: string; dotColour?: string; onPress: () => void }) {
  return (
    <BaseButton
      onPress={props.onPress}
      accessibilityLabel={props.detail ? `${props.name}, ${props.detail}` : props.name}
      class="h-8 flex-row items-center gap-2 rounded-md px-2 hover:bg-hover focus-visible:bg-hover"
    >
      <If when={props.dotColour}>
        {(colour) => <View class="h-2 w-2 rounded-full" style={{ backgroundColor: colour() }} />}
      </If>
      <Text class="flex-1 text-[13px] text-foreground">{props.name}</Text>
      <Text class="text-xs text-faint">{props.detail}</Text>
    </BaseButton>
  );
}

export function PopoverDivider() {
  return <View class="mx-1 my-1 h-px bg-border" />;
}
