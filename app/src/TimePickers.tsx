// The two ways to pick a time, shared by Later, reminders and to-dos: typing
// it ("fri 9am", "in 2 days") above the ready-made choices, or a day on a
// month calendar plus a time.
import { signal, Text, View } from "nsh";
import { Calendar, Input, TimeField } from "nsh/base";
import type { LaterChoice } from "./core-types/LaterChoice";
import { laterChoices } from "./store";
import { Button } from "./ui/Button";
import { CALENDAR_CLASSES, CalendarItem } from "./ui/CalendarItem";
import { PopoverRow } from "./ui/PopoverRow";

/** The time the typed words mean, if any: the core names it after the words. */
export function typedChoice(words: string) {
  const name = words.trim().toLowerCase();
  return laterChoices(words).find((choice) => choice.name === name);
}

export function TypedTimeChoices(props: { label: string; onChoose: (choice: LaterChoice) => void }) {
  const typed = signal("");
  return (
    <>
      <Input
        value={typed()}
        onChange={({ value }) => typed.set(value)}
        onSubmit={() => {
          const choice = typedChoice(typed());
          if (choice) props.onChoose(choice);
        }}
        autoFocus
        placeholder="Type a time: fri 9am, in 2 days"
        accessibilityLabel={props.label}
        class="mb-1 h-8 rounded-(--radius) border border-border bg-background px-2 text-[13px] text-foreground placeholder:text-faint"
      />
      <Each of={laterChoices(typed())} key={(choice) => `${choice.name} ${choice.until}`}>
        {(choice) => <PopoverRow name={choice().name} detail={choice().timeLabel} onPress={() => props.onChoose(choice())} />}
      </Each>
    </>
  );
}

export function PickedDayAndTime(props: { timeLabel: string; onChoose: (choice: LaterChoice) => void }) {
  const pickedDay = signal<string | null>(null);
  const pickedTime = signal("09:00");
  const pickedChoice = () => {
    const day = pickedDay();
    return day ? typedChoice(`${day} ${pickedTime()}`) : undefined;
  };
  return (
    <>
      <Calendar
        value={pickedDay()}
        onChange={({ value }) => pickedDay.set(typeof value === "string" ? value : null)}
        accessibilityLabel="Pick a day"
        {...CALENDAR_CLASSES}
        renderItem={(entry) => <CalendarItem entry={entry} />}
      />
      <View class="flex-row items-center gap-2 px-1 pt-1">
        <Text class="text-[13px] text-muted-foreground">At</Text>
        <TimeField
          value={pickedTime()}
          onChange={({ value }) => pickedTime.set(value)}
          accessibilityLabel={props.timeLabel}
          class="h-7 flex-row items-center rounded-(--radius) border border-border bg-background px-2"
          segmentClass="rounded px-0.5 text-[13px] text-foreground focus:bg-selected"
          separatorClass="text-[13px] text-faint"
        />
        <View class="flex-1" />
        <If when={pickedChoice()}>
          {(choice) => <Button label={choice().timeLabel} look="confirm" onPress={() => props.onChoose(choice())} />}
        </If>
      </View>
    </>
  );
}
