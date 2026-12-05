// "Later": puts the open conversation off until a preset time, a typed one
// ("fri 9am", "in 2 days"), or a day and time picked on a calendar.
import { signal, Text, View } from "nsh";
import { Button as BaseButton, Calendar, type CalendarEntry, Input, Popover, TimeField } from "nsh/base";
import type { LaterChoice } from "./core-types/LaterChoice";
import { laterChoices, putConversationOff } from "./store";
import { Button, PopupTrigger } from "./ui/Button";

const MONTH_NAMES = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
const WEEKDAY_LETTERS = ["S", "M", "T", "W", "T", "F", "S"];

export function LaterPopover(props: { conversationId: string }) {
  const isOpen = signal(false);
  const typed = signal("");
  const pickedDay = signal<string | null>(null);
  const pickedTime = signal("09:00");
  const choices = () => laterChoices(typed());
  const pickedChoice = () => {
    const day = pickedDay();
    return day ? typedChoice(`${day} ${pickedTime()}`) : undefined;
  };
  const choose = (choice: LaterChoice) => {
    isOpen.set(false);
    putConversationOff(props.conversationId, choice);
  };

  return (
    <Popover
      open={isOpen()}
      onOpenChange={({ open }) => {
        isOpen.set(open);
        typed.set("");
        pickedDay.set(null);
      }}
      align="start"
      offset={6}
      margin={8}
      popupClass="w-[300px] gap-1 rounded-xl border border-border bg-card p-1.5 shadow-lg"
      trigger={<PopupTrigger label="Later" icon="later" look="quiet" isOpen={isOpen()} />}
    >
      <Input
        value={typed()}
        onChange={({ value }) => typed.set(value)}
        onSubmit={() => {
          const choice = typedChoice(typed());
          if (choice) choose(choice);
        }}
        autoFocus
        placeholder="Type a time: fri 9am, in 2 days"
        accessibilityLabel="Type when it comes back"
        class="mb-1 h-8 rounded-(--radius) border border-border bg-background px-2 text-[13px] text-foreground placeholder:text-faint"
      />
      <Each of={choices()} key={(choice) => `${choice.name} ${choice.until}`}>
        {(choice) => <ChoiceRow choice={choice()} onPress={() => choose(choice())} />}
      </Each>
      <View class="mx-1 my-1 h-px bg-border" />
      <Calendar
        value={pickedDay()}
        onChange={({ value }) => pickedDay.set(typeof value === "string" ? value : null)}
        accessibilityLabel="Pick a day"
        headerClass="flex-row items-center justify-between px-1 pb-1"
        rowClass="flex-row justify-between"
        itemClass="group h-8 w-9 items-center justify-center rounded-md hover:bg-hover selected:bg-primary data-outside:opacity-40 disabled:opacity-30"
        renderItem={(entry) => <CalendarItem entry={entry} />}
      />
      <View class="flex-row items-center gap-2 px-1 pt-1">
        <Text class="text-[13px] text-muted-foreground">At</Text>
        <TimeField
          value={pickedTime()}
          onChange={({ value }) => pickedTime.set(value)}
          accessibilityLabel="Time it comes back"
          class="h-7 flex-row items-center rounded-(--radius) border border-border bg-background px-2"
          segmentClass="rounded px-0.5 text-[13px] text-foreground focus:bg-selected"
          separatorClass="text-[13px] text-faint"
        />
        <View class="flex-1" />
        <If when={pickedChoice()}>
          {(choice) => <Button label={choice().timeLabel} look="confirm" onPress={() => choose(choice())} />}
        </If>
      </View>
    </Popover>
  );
}

/** The time the typed words mean, if any: the core names it after the words. */
function typedChoice(words: string) {
  const name = words.trim().toLowerCase();
  return laterChoices(words).find((choice) => choice.name === name);
}

function ChoiceRow(props: { choice: LaterChoice; onPress: () => void }) {
  return (
    <BaseButton
      onPress={props.onPress}
      accessibilityLabel={`${props.choice.name}, ${props.choice.timeLabel}`}
      class="h-8 flex-row items-center gap-2 rounded-md px-2 hover:bg-hover focus-visible:bg-hover"
    >
      <Text class="flex-1 text-[13px] text-foreground">{props.choice.name}</Text>
      <Text class="text-xs text-faint">{props.choice.timeLabel}</Text>
    </BaseButton>
  );
}

function CalendarItem(props: { entry: CalendarEntry }) {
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
