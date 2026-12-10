// The filter box and the chips in the Inbox header that narrow the list down together:
// words, any number of people, a year and a month, and only mail with attachments.
import { Scroll, signal, Text, View } from "nsh";
import { Button as BaseButton, Input, Popover } from "nsh/base";
import { changeFilters, clearFilters, filterChoices, filters } from "./store";
import { Icon, type IconName } from "./ui/Icon";

const MONTH_NAMES = [
  "January",
  "February",
  "March",
  "April",
  "May",
  "June",
  "July",
  "August",
  "September",
  "October",
  "November",
  "December",
];
/** Past this many rows of years, the year grid scrolls. */
const MOST_YEAR_ROWS_SHOWN = 6;
const POPUP_LOOK = "min-w-[200px] rounded-xl border border-border bg-card p-1.5 shadow-lg";
const PERSON_ROW_LOOK = "h-8 flex-row items-center gap-2 rounded-md px-2 hover:bg-hover focus:bg-hover";

/** The names of the people chosen, by address, for the People chip. */
const chosenPeopleNames = signal<Record<string, string>>({});

export function FilterChips() {
  const anyFilterIsOn = () => {
    const chosen = filters();
    return Boolean(chosen.onlyWithAttachments || chosen.people?.length || chosen.year || chosen.searchText);
  };
  return (
    <>
      <View class="h-[32px] max-w-[340px] flex-1 flex-row items-center gap-2 rounded-(--radius) border border-border bg-card px-2.5 shadow-sm">
        <Icon name="filter" size={14} />
        <Input
          value={filters().searchText ?? ""}
          onChange={({ value }) => changeFilters({ searchText: value })}
          placeholder="Filter inbox"
          accessibilityLabel="Filter by words"
          class="h-7 flex-1 text-[13px] text-foreground placeholder:text-faint"
        />
      </View>
      <PeopleChip />
      <DateChip />
      <BaseButton
        onPress={() => changeFilters({ onlyWithAttachments: !filters().onlyWithAttachments })}
        selected={Boolean(filters().onlyWithAttachments)}
        accessibilityLabel="Only with attachments"
        class={chipLook(Boolean(filters().onlyWithAttachments))}
      >
        <Icon name="attachment" size={14} color={filters().onlyWithAttachments ? "foreground" : "muted-foreground"} />
        <Text class={`text-[12.5px] ${filters().onlyWithAttachments ? "font-medium text-foreground" : "text-muted-foreground"}`}>
          Attachment
        </Text>
        <If when={filters().onlyWithAttachments}>
          <Icon name="close" size={12} color="muted-foreground" />
        </If>
      </BaseButton>
      <If when={anyFilterIsOn()}>
        <BaseButton onPress={clearFilters} accessibilityLabel="Clear filters" class="h-[32px] justify-center rounded-(--radius) px-2 hover:bg-hover">
          <Text class="text-[12.5px] text-muted-foreground">Clear</Text>
        </BaseButton>
      </If>
    </>
  );
}

function chipLook(isOn: boolean) {
  const colors = isOn ? "border-ring/40 bg-card" : "border-border bg-card hover:bg-hover";
  return `h-[32px] flex-row items-center gap-1.5 rounded-(--radius) border px-2.5 shadow-sm ${colors}`;
}

/** A chip that opens its choices; once something is chosen it shows it, in place of its name. */
function ChipFace(props: { label: string; icon: IconName; isOn: boolean }) {
  return (
    <View accessibilityLabel={props.label} class={chipLook(props.isOn)}>
      <Icon name={props.icon} size={14} color={props.isOn ? "foreground" : "muted-foreground"} />
      <Text class={`line-clamp-1 max-w-[180px] text-[12.5px] ${props.isOn ? "font-medium text-foreground" : "text-muted-foreground"}`}>
        {props.label}
      </Text>
      <Icon name="chevronDown" size={13} color="muted-foreground" />
    </View>
  );
}

/** A year, then a month of it, as small grids of buttons. */
function DateChip() {
  const isOpen = signal(false);
  const year = () => filters().year;
  const month = () => filters().month;
  /** Only the years that have mail, newest first. */
  const years = () => filterChoices("").years;
  const label = () => (year() ? [month() ? MONTH_NAMES[month()! - 1].slice(0, 3) : "", String(year())].join(" ").trim() : "Date");
  return (
    <Popover
      open={isOpen()}
      onOpenChange={({ open }) => isOpen.set(open)}
      align="end"
      offset={4}
      popupClass={`${POPUP_LOOK} w-[260px] gap-1`}
      trigger={<ChipFace label={label()} icon="calendar" isOn={Boolean(year())} />}
    >
      <GridLabel text="Year" />
      <Scroll class={years().length > MOST_YEAR_ROWS_SHOWN * 4 - 1 ? "h-[170px]" : ""}>
        <View class="flex-row flex-wrap gap-[3px] px-1">
          <GridChoice label="Any" isChosen={!year()} onPress={() => changeFilters({ year: null, month: null })} />
          <Each of={years()}>
            {(choice) => (
              <GridChoice
                label={String(choice())}
                isChosen={year() === choice()}
                onPress={() => changeFilters({ year: choice(), month: null })}
              />
            )}
          </Each>
        </View>
      </Scroll>
      <If when={year()}>
        <GridLabel text="Month" />
        <View class="flex-row flex-wrap gap-[3px] px-1 pb-1">
          <GridChoice label="Any" isChosen={!month()} onPress={() => changeFilters({ month: null })} />
          <Each of={MONTH_NAMES}>
            {(name, index) => (
              <GridChoice
                label={name().slice(0, 3)}
                isChosen={month() === index() + 1}
                onPress={() => changeFilters({ month: index() + 1 })}
              />
            )}
          </Each>
        </View>
      </If>
    </Popover>
  );
}

function GridLabel(props: { text: string }) {
  return <Text class="px-1.5 pb-0.5 pt-1.5 text-[11.5px] font-semibold text-faint">{props.text}</Text>;
}

function GridChoice(props: { label: string; isChosen: boolean; onPress: () => void }) {
  return (
    <BaseButton
      onPress={props.onPress}
      selected={props.isChosen}
      accessibilityLabel={props.label}
      class={`h-[26px] w-[56px] items-center justify-center rounded-[7px] border ${props.isChosen ? "border-foreground bg-foreground" : "border-border hover:bg-hover"}`}
    >
      <Text class={`text-xs ${props.isChosen ? "text-background" : "text-foreground"}`}>{props.label}</Text>
    </BaseButton>
  );
}

/** Finds people by name or address as they are typed; each one picked is added, or taken off again. */
function PeopleChip() {
  const typed = signal("");
  const people = () => filters().people ?? [];
  const label = () => (people().length === 0 ? "People" : people().map((address) => chosenPeopleNames()[address] ?? address).join(", "));
  const toggle = (name: string, address: string) => {
    chosenPeopleNames.set({ ...chosenPeopleNames(), [address]: name });
    const isChosen = people().includes(address);
    changeFilters({ people: isChosen ? people().filter((chosen) => chosen !== address) : [...people(), address] });
  };
  return (
    <Popover
      onOpenChange={() => typed.set("")}
      align="start"
      offset={4}
      popupClass={`${POPUP_LOOK} max-h-[360px] w-[280px] gap-0.5`}
      trigger={<ChipFace label={label()} icon="people" isOn={people().length > 0} />}
    >
      <Input
        value={typed()}
        onChange={({ value }) => typed.set(value)}
        autoFocus
        placeholder="Name or address"
        accessibilityLabel="Find a person"
        class="mb-1 h-8 rounded-(--radius) border border-border bg-background px-2 text-[13px] text-foreground placeholder:text-faint"
      />
      <If when={people().length > 0}>
        <PersonRow name="Anyone" detail="" isChosen={false} onPress={() => changeFilters({ people: [] })} />
      </If>
      <Each of={filterChoices(typed()).people} key={(person) => person.emailAddress}>
        {(person) => (
          <PersonRow
            name={person().name}
            detail={person().emailAddress}
            isChosen={people().includes(person().emailAddress)}
            onPress={() => toggle(person().name, person().emailAddress)}
          />
        )}
      </Each>
    </Popover>
  );
}

function PersonRow(props: { name: string; detail: string; isChosen: boolean; onPress: () => void }) {
  return (
    <BaseButton onPress={props.onPress} selected={props.isChosen} accessibilityLabel={props.name} class={PERSON_ROW_LOOK}>
      <View class="w-4">
        <If when={props.isChosen}>
          <Icon name="done" size={14} color="foreground" />
        </If>
      </View>
      <Text class="line-clamp-1 text-[13px] text-foreground">{props.name}</Text>
      <Text class="line-clamp-1 flex-1 text-xs text-faint">{props.detail}</Text>
    </BaseButton>
  );
}
