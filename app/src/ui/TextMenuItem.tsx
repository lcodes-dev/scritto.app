// A menu's look and its plain one-line rows.
import { Text } from "nsh";
import { MenuItem } from "nsh/base";

export const MENU_POPUP_CLASS = "rounded-xl border border-border bg-card p-1.5 shadow-lg";

export function TextMenuItem(props: { label: string; onSelect: () => void }) {
  return (
    <MenuItem onSelect={props.onSelect} class="h-8 flex-row items-center rounded-md px-2 hover:bg-hover focus:bg-hover">
      <Text class="text-[13px] text-foreground">{props.label}</Text>
    </MenuItem>
  );
}
