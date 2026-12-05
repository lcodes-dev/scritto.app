// The app's buttons. Plain and bordered by default; blue only for a final confirm.
import { Text, View } from "nsh";
import { Button as BaseButton } from "nsh/base";
import { Icon, type IconName } from "./Icon";

type ButtonLook = "bordered" | "quiet" | "confirm";

const LOOKS: Record<ButtonLook, { box: string; label: string }> = {
  bordered: {
    box: "border border-border bg-card hover:bg-hover active:bg-selected",
    label: "text-foreground",
  },
  quiet: {
    box: "hover:bg-hover active:bg-selected",
    label: "text-muted-foreground hover:text-foreground",
  },
  confirm: {
    box: "bg-primary hover:opacity-90 active:opacity-80",
    label: "text-primary-foreground",
  },
};

export function Button(props: {
  label: string;
  onPress: () => void;
  look?: ButtonLook;
  icon?: IconName;
  hideLabel?: boolean;
  hint?: string;
}) {
  const look = () => LOOKS[props.look ?? "bordered"];
  return (
    <BaseButton
      onPress={props.onPress}
      accessibilityLabel={props.label}
      accessibilityHint={props.hint}
      class={`h-7 flex-row items-center gap-1.5 rounded-(--radius) px-2.5 focus-visible:border-ring ${look().box}`}
    >
      <If when={props.icon}>
        {(icon) => <Icon name={icon()} color={props.look === "confirm" ? "primary-foreground" : "muted-foreground"} />}
      </If>
      <If when={!props.hideLabel}>
        <Text class={`text-[13px] font-medium ${look().label}`}>{props.label}</Text>
      </If>
    </BaseButton>
  );
}

/** Looks like a button and opens a popover or menu, which handles the press. */
export function PopupTrigger(props: {
  label: string;
  icon?: IconName;
  look?: ButtonLook;
  isOpen?: boolean;
  hideLabel?: boolean;
}) {
  const look = () => LOOKS[props.look ?? "bordered"];
  return (
    <View
      accessibilityLabel={props.label}
      tooltip={props.hideLabel ? props.label : undefined}
      class={`h-7 flex-row items-center gap-1.5 rounded-(--radius) px-2.5 ${look().box} ${props.isOpen ? "bg-selected" : ""}`}
    >
      <If when={props.icon}>{(icon) => <Icon name={icon()} />}</If>
      <If when={!props.hideLabel}>
        <Text class={`text-[13px] font-medium ${look().label}`}>{props.label}</Text>
      </If>
    </View>
  );
}

/** A thin vertical line between groups of toolbar buttons. */
export function ToolbarDivider() {
  return <View class="mx-1.5 h-5 w-px bg-border" />;
}
