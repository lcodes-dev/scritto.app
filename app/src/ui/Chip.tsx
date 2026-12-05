// The small chips of the to-do and event panels (date, reminder, list): dashed
// until set, then solid; amber when due today, red when overdue.
import { Text, View } from "nsh";
import { Button as BaseButton } from "nsh/base";
import { Icon, type IconName } from "./Icon";

type ChipLook = "unset" | "set" | "today" | "overdue";

const LOOKS: Record<ChipLook, { box: string; label: string }> = {
  unset: { box: "border-dashed border-border hover:bg-hover", label: "text-muted-foreground" },
  set: { box: "border-border bg-card hover:bg-hover", label: "text-foreground" },
  today: { box: "border-transparent bg-warn-soft", label: "text-warn" },
  overdue: { box: "border-transparent bg-destructive/10", label: "text-destructive" },
};

function ChipContent(props: { label: string; icon?: IconName; dotColour?: string; look: ChipLook }) {
  return (
    <>
      <If when={props.dotColour}>
        {(colour) => <View class="h-2 w-2 rounded-full" style={{ backgroundColor: colour() }} />}
      </If>
      <If when={props.icon}>{(icon) => <Icon name={icon()} size={14} />}</If>
      <Text class={`text-[12.5px] font-medium ${LOOKS[props.look].label}`}>{props.label}</Text>
    </>
  );
}

const chipClass = (look: ChipLook) => `h-7 flex-row items-center gap-1.5 rounded-(--radius) border px-2.5 ${LOOKS[look].box}`;

/** A chip that opens a popover or menu, which handles the press. */
export function ChipTrigger(props: { label: string; icon?: IconName; dotColour?: string; look: ChipLook }) {
  return (
    <View accessibilityLabel={props.label} class={chipClass(props.look)}>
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
      class={chipClass(props.look)}
    >
      <ChipContent {...props} />
    </BaseButton>
  );
}
