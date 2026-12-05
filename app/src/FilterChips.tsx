// The row of chips under the Inbox header that narrows the list down:
// unread, with attachments, one account, one person, a year and a month.
import type { JSX } from "nsh";
import { signal, Text, View } from "nsh";
import { Button as BaseButton, Input, Menu, MenuItem, Popover } from "nsh/base";
import { changeFilters, clearFilters, filterChoices, filters, sidebar } from "./store";
import { Icon } from "./ui/Icon";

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
const MENU_ROW_LOOK = "h-8 flex-row items-center gap-2 rounded-md px-2 hover:bg-hover focus:bg-hover";

export function FilterChips() {
  const anyFilterIsOn = () => {
    const chosen = filters();
    return Boolean(chosen.onlyUnread || chosen.onlyWithAttachments || chosen.accountId || chosen.person || chosen.year);
  };
  return (
    <View class="flex-row flex-wrap items-center gap-1.5 border-b border-border bg-card px-4 py-2">
      <ToggleChip
        label="Unread"
        isOn={Boolean(filters().onlyUnread)}
        onPress={() => changeFilters({ onlyUnread: !filters().onlyUnread })}
      />
      <ToggleChip
        label="Attachments"
        isOn={Boolean(filters().onlyWithAttachments)}
        onPress={() => changeFilters({ onlyWithAttachments: !filters().onlyWithAttachments })}
      />
      <AccountChip />
      <PersonChip />
      <YearChip />
      <If when={filters().year}>
        <MonthChip />
      </If>
      <If when={anyFilterIsOn()}>
        <BaseButton onPress={clearFilters} class="h-7 justify-center rounded-full px-2.5 hover:bg-hover">
          <Text class="text-[12.5px] text-muted-foreground">Clear</Text>
        </BaseButton>
      </If>
    </View>
  );
}

function chipLook(isOn: boolean) {
  const colors = isOn ? "border-foreground/40 bg-selected" : "border-border bg-card hover:bg-hover";
  return `h-7 flex-row items-center gap-1 rounded-full border px-3 ${colors}`;
}

function ToggleChip(props: { label: string; isOn: boolean; onPress: () => void }) {
  return (
    <BaseButton onPress={props.onPress} selected={props.isOn} accessibilityLabel={props.label} class={chipLook(props.isOn)}>
      <Text class="text-[12.5px] text-foreground">{props.label}</Text>
    </BaseButton>
  );
}

/** A chip that opens a menu; it shows the chosen value once there is one. */
function MenuChip(props: { label: string; chosen: string | null; children: JSX.Element }) {
  return (
    <Menu
      popupClass={POPUP_LOOK}
      offset={4}
      trigger={
        <View accessibilityLabel={props.chosen ?? props.label} class={chipLook(props.chosen !== null)}>
          <Text class="text-[12.5px] text-foreground">{props.chosen ?? props.label}</Text>
          <Icon name="chevronDown" size={13} color="faint" />
        </View>
      }
    >
      {props.children}
    </Menu>
  );
}

function MenuRow(props: { label: string; color?: string; onSelect: () => void }) {
  return (
    <MenuItem onSelect={props.onSelect} class={MENU_ROW_LOOK}>
      <If when={props.color}>
        {(color) => <View class="h-2 w-2 rounded-full" style={{ backgroundColor: color() }} />}
      </If>
      <Text class="text-[13px] text-foreground">{props.label}</Text>
    </MenuItem>
  );
}

function AccountChip() {
  const accounts = () => sidebar().accounts;
  const chosenName = () => accounts().find((account) => account.accountId === filters().accountId)?.name ?? null;
  return (
    <MenuChip label="Account" chosen={chosenName()}>
      <MenuRow label="All accounts" onSelect={() => changeFilters({ accountId: null })} />
      <Each of={accounts()} key={(account) => account.accountId}>
        {(account) => (
          <MenuRow
            label={account().name}
            color={account().color}
            onSelect={() => changeFilters({ accountId: account().accountId })}
          />
        )}
      </Each>
    </MenuChip>
  );
}

function YearChip() {
  return (
    <MenuChip label="Year" chosen={filters().year ? String(filters().year) : null}>
      <MenuRow label="Any year" onSelect={() => changeFilters({ year: null, month: null })} />
      <Each of={filterChoices("").years}>
        {(year) => <MenuRow label={String(year())} onSelect={() => changeFilters({ year: year(), month: null })} />}
      </Each>
    </MenuChip>
  );
}

function MonthChip() {
  const month = () => filters().month;
  return (
    <MenuChip label="Month" chosen={month() ? MONTH_NAMES[month()! - 1] : null}>
      <MenuRow label="Whole year" onSelect={() => changeFilters({ month: null })} />
      <Each of={MONTH_NAMES}>
        {(name, index) => <MenuRow label={name()} onSelect={() => changeFilters({ month: index() + 1 })} />}
      </Each>
    </MenuChip>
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
        <View accessibilityLabel={filters().person ?? "Person"} class={chipLook(Boolean(filters().person))}>
          <Text class="text-[12.5px] text-foreground">{filters().person ?? "Person"}</Text>
          <Icon name="chevronDown" size={13} color="faint" />
        </View>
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
    <BaseButton onPress={props.onPress} accessibilityLabel={props.name} class={MENU_ROW_LOOK}>
      <Text class="line-clamp-1 text-[13px] text-foreground">{props.name}</Text>
      <Text class="line-clamp-1 flex-1 text-xs text-faint">{props.detail}</Text>
    </BaseButton>
  );
}
