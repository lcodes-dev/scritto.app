// "Later": puts the open conversation off until a preset time, a typed one
// ("fri 9am", "in 2 days"), or a day and time picked on a calendar.
import { signal } from "nsh";
import { Popover } from "nsh/base";
import type { LaterChoice } from "./core-types/LaterChoice";
import { putConversationOff } from "./store";
import { PickedDayAndTime, TypedTimeChoices } from "./TimePickers";
import { PopupTrigger } from "./ui/Button";
import { PopoverDivider } from "./ui/PopoverRow";

export function LaterPopover(props: { conversationId: string; look?: "quiet" | "bordered" }) {
  const isOpen = signal(false);
  const choose = (choice: LaterChoice) => {
    isOpen.set(false);
    putConversationOff(props.conversationId, choice);
  };
  return (
    <Popover
      open={isOpen()}
      onOpenChange={({ open }) => isOpen.set(open)}
      align="start"
      offset={6}
      margin={8}
      popupClass="w-[300px] gap-1 rounded-xl border border-border bg-card p-1.5 shadow-lg"
      trigger={<PopupTrigger label="Later" icon="later" look={props.look ?? "quiet"} isOpen={isOpen()} />}
    >
      <TypedTimeChoices label="Type when it comes back" onChoose={choose} />
      <PopoverDivider />
      <PickedDayAndTime timeLabel="Time it comes back" onChoose={choose} />
    </Popover>
  );
}
