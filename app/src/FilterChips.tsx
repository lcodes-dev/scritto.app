// The search box and the chips in the Inbox header that narrow the list down:
// one person, with attachments, a year and a month.
import { signal, Text, View } from "nsh";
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
const POPUP_LOOK = "min-w-[200px] max-h-[360px] rounded-xl border border-border bg-card p-1.5 shadow-lg";
const PERSON_ROW_LOOK = "h-8 flex-row items-center gap-2 rounded-md px-2 hover:bg-hover focus:bg-hover";

export function FilterChips() {
  const anyFilterIsOn = () => {
    const chosen = filters();
    return Boolean(chosen.onlyWithAttachments || chosen.person || chosen.year || chosen.searchText);
  };
  return (
    <>
      <View class="h-[30px] max-w-[420px] flex-1 flex-row items-center gap-1.5 rounded-(--radius) border border-border bg-card px-2.5">
        <Icon name="search" size={15} />
        <Input
          value={filters().searchText ?? ""}
          onChange={({ value }) => changeFilters({ searchText: value })}
          placeholder="Search"
          accessibilityLabel="Search all mail"
          class="h-7 flex-1 text-[13.5px] text-foreground placeholder:text-faint"
        />
      </View>
      <PersonChip />
      <BaseButton
        onPress={() => changeFilters({ onlyWithAttachments: !filters().onlyWithAttachments })}
        selected={Boolean(filters().onlyWithAttachments)}
        accessibilityLabel="Has attachment"
        tooltip="Has attachment"
        class={chipLook(Boolean(filters().onlyWithAttachments))}
      >
        <Icon name="attachment" size={14} color={filters().onlyWithAttachments ? "primary-soft-foreground" : "muted-foreground"} />
      </BaseButton>
      <DateChip />
      <If when={anyFilterIsOn()}>
        <BaseButton onPress={clearFilters} accessibilityLabel="Clear filters" tooltip="Clear filters" class={chipLook(false)}>
          <Icon name="close" size={14} />
        </BaseButton>
      </If>
    </>
  );
}

function chipLook(isOn: boolean) {
  const colors = isOn ? "border-transparent bg-primary-soft" : "border-border bg-card hover:bg-hover";
  return `h-[30px] flex-row items-center gap-1 rounded-(--radius) border px-2 ${colors}`;
}

function ChipFace(props: { label: string; icon: IconName; isOn: boolean }) {
  return (
    <View accessibilityLabel={props.label} class={chipLook(props.isOn)}>
      <Icon name={props.icon} size={14} color={props.isOn ? "primary-soft-foreground" : "muted-foreground"} />
      <Text
        class={`line-clamp-1 max-w-[92px] text-[12.5px] ${props.isOn ? "font-medium text-primary-soft-foreground" : "text-muted-foreground"}`}
      >
        {props.label}
      </Text>
      <Icon name="chevronDown" size={14} color={props.isOn ? "primary-soft-foreground" : "muted-foreground"} />
    </View>
  );
}

/** A year, then a month of it, as small grids of buttons. */
function DateChip() {
  const isOpen = signal(false);
  const year = () => filters().year;
  const month = () => filters().month;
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
      <View class="flex-row flex-wrap gap-[3px] px-1">
        <GridChoice label="Any" isChosen={!year()} onPress={() => changeFilters({ year: null, month: null })} />
        <Each of={filterChoices("").years}>
          {(choice) => (
            <GridChoice
              label={String(choice())}
              isChosen={year() === choice()}
              onPress={() => changeFilters({ year: choice(), month: null })}
            />
          )}
        </Each>
      </View>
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

/** Finds people by name or address as they are typed. */
function PersonChip() {
  const isOpen = signal(false);
  const typed = signal("");
  const choose = (person: string | null) => {
    isOpen.set(false);
    changeFilters({ person });
  };
  return (
    <Popover
      open={isOpen()}
      onOpenChange={({ open }) => {
        isOpen.set(open);
        typed.set("");
      }}
      align="start"
      offset={4}
      popupClass={`${POPUP_LOOK} w-[280px] gap-0.5`}
      trigger={
        <ChipFace label={filters().person ?? "From"} icon="people" isOn={Boolean(filters().person)} />
      }
    >
      <Input
        value={typed()}
        onChange={({ value }) => typed.set(value)}
        autoFocus
        placeholder="Name or address"
        accessibilityLabel="Find a person"
        class="mb-1 h-8 rounded-(--radius) border border-border bg-background px-2 text-[13px] text-foreground placeholder:text-faint"
      />
      <If when={filters().person}>
        <PersonRow name="Anyone" detail="" onPress={() => choose(null)} />
      </If>
      <Each of={filterChoices(typed()).people} key={(person) => person.emailAddress}>
        {(person) => (
          <PersonRow
            name={person().name}
            detail={person().emailAddress}
            onPress={() => choose(person().emailAddress)}
          />
        )}
      </Each>
    </Popover>
  );
}

function PersonRow(props: { name: string; detail: string; onPress: () => void }) {
  return (
    <BaseButton onPress={props.onPress} accessibilityLabel={props.name} class={PERSON_ROW_LOOK}>
      <Text class="line-clamp-1 text-[13px] text-foreground">{props.name}</Text>
      <Text class="line-clamp-1 flex-1 text-xs text-faint">{props.detail}</Text>
    </BaseButton>
  );
}
