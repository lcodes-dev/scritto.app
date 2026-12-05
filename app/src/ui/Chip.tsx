// The small rounded chips of the to-do and event panels (date, reminder, list):
// faint until set, then in the foreground colour, red when overdue.
import { Text, View } from "nsh";
import { Button as BaseButton } from "nsh/base";
import { Icon, type IconName } from "./Icon";

type ChipLook = "unset" | "set" | "overdue";

const LOOKS: Record<ChipLook, string> = {
  unset: "text-muted-foreground",
  set: "text-foreground",
  overdue: "text-destructive",
};

function ChipContent(props: { label: string; icon?: IconName; dotColour?: string; look: ChipLook }) {
  return (
    <>
      <If when={props.dotColour}>
        {(colour) => <View class="h-2 w-2 rounded-full" style={{ backgroundColor: colour() }} />}
      </If>
      <If when={props.icon}>{(icon) => <Icon name={icon()} size={14} />}</If>
      <Text class={`text-[12.5px] font-medium ${LOOKS[props.look]}`}>{props.label}</Text>
    </>
  );
}

const CHIP_CLASS = "h-7 flex-row items-center gap-1.5 rounded-full border border-border bg-card px-2.5 hover:bg-hover";

/** A chip that opens a popover or menu, which handles the press. */
export function ChipTrigger(props: { label: string; icon?: IconName; dotColour?: string; look: ChipLook }) {
  return (
    <View accessibilityLabel={props.label} class={CHIP_CLASS}>
      <ChipContent {...props} />
    </View>
  );
}

export function ChipButton(props: {
  label: string;
  icon?: IconName;
  dotColour?: string;
  look: ChipLook;
  onPress: () => void;
  hint?: string;
}) {
  return (
    <BaseButton
      onPress={props.onPress}
      accessibilityLabel={props.label}
      accessibilityHint={props.hint}
      class={CHIP_CLASS}
    >
      <ChipContent {...props} />
    </BaseButton>
  );
}
