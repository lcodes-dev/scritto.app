// The round box that ticks off a to-do, a step or a reminder, in its list's colour.
import { Checkbox } from "nsh/base";
import { Icon } from "./Icon";

export function DoneCheck(props: {
  isDone: boolean;
  colour: string;
  label: string;
  onChange: (isDone: boolean) => void;
  size?: number;
}) {
  const size = () => props.size ?? 18;
  return (
    <Checkbox
      checked={props.isDone}
      onChange={({ checked }) => props.onChange(checked)}
      accessibilityLabel={props.isDone ? `${props.label}, done` : props.label}
      hitSlop={6}
      indicatorClass="items-center justify-center rounded-full border-[1.6px]"
      indicatorStyle={{
        width: size(),
        height: size(),
        borderColor: props.colour,
        backgroundColor: props.isDone ? props.colour : "transparent",
      }}
      indicator={props.isDone ? <Icon name="done" size={size() - 6} color="primary-foreground" /> : undefined}
    />
  );
}
