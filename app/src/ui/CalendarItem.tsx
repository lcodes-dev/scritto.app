// How the month calendars in popovers draw their days, weekdays and arrows.
import { Text } from "nsh";
import type { CalendarEntry } from "nsh/base";

const MONTH_NAMES = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
const WEEKDAY_LETTERS = ["S", "M", "T", "W", "T", "F", "S"];

export const CALENDAR_CLASSES = {
  headerClass: "flex-row items-center justify-between px-1 pb-1",
  rowClass: "flex-row justify-between",
  itemClass:
    "group h-8 w-9 items-center justify-center rounded-md hover:bg-hover selected:bg-primary data-outside:opacity-40 disabled:opacity-30",
};

export function CalendarItem(props: { entry: CalendarEntry }) {
  const label = () => {
    const entry = props.entry;
    if (entry.kind === "previous") return "‹";
    if (entry.kind === "next") return "›";
    if (entry.kind === "weekday") return WEEKDAY_LETTERS[entry.value];
    if (entry.kind === "monthToggle" || entry.kind === "month") return MONTH_NAMES[entry.month - 1];
    return String(entry.value);
  };
  const isWeekday = () => props.entry.kind === "weekday";
  return (
    <Text
      class={`text-[12.5px] group-selected:text-primary-foreground ${isWeekday() ? "text-faint" : "text-foreground"} ${props.entry.today ? "font-semibold" : ""}`}
    >
      {label()}
    </Text>
  );
}
