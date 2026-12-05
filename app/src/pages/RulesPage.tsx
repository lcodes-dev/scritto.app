// Rules: what happens to new mail on its own. A rule reads like a sentence,
// "When the sender contains “figma.com”, archive it", and also runs on the
// inbox when it is added.
import { Scroll, signal, Text, View } from "nsh";
import { Input, Menu, MenuItem } from "nsh/base";
import type { RuleChoice } from "../core-types/RuleChoice";
import type { RuleRow } from "../core-types/RuleRow";
import { addRule, removeRule, rules } from "../store";
import { Button } from "../ui/Button";
import { Icon } from "../ui/Icon";
import { Card, PageColumn, PageHeader, SectionLabel } from "../ui/Layout";

export function RulesPage() {
  return (
    <View class="flex-1">
      <PageHeader title="Rules" />
      <Scroll class="flex-1">
        <PageColumn>
          <Text class="px-1 pt-2 text-[13px] text-muted-foreground">
            Rules run on new mail as soon as Scritto downloads it, while the app is open.
          </Text>
          <SectionLabel text="New rule" />
          <NewRuleForm />
          <If when={rules().rules.length > 0}>
            <SectionLabel text="Your rules" count={rules().rules.length} />
            <Card>
              <Each of={rules().rules} key={(rule) => rule.ruleId}>
                {(rule) => <RuleRowView rule={rule()} />}
              </Each>
            </Card>
          </If>
        </PageColumn>
      </Scroll>
    </View>
  );
}

function NewRuleForm() {
  const field = signal("sender");
  const contains = signal("");
  const action = signal("archive");
  const problem = signal<string | null>(null);
  const add = () => {
    problem.set(addRule({ field: field(), contains: contains(), action: action() }));
    if (!problem()) contains.set("");
  };
  return (
    <View class="gap-2">
      <View class="flex-row flex-wrap items-center gap-2 rounded-xl border border-border bg-card p-3">
        <Text class="text-[13.5px] text-foreground">When the</Text>
        <ChoiceMenu label="Part of the email" choices={rules().fields} chosen={field()} onChoose={field.set} />
        <Text class="text-[13.5px] text-foreground">contains</Text>
        <Input
          value={contains()}
          onChange={({ value }) => contains.set(value)}
          onSubmit={add}
          placeholder="figma.com"
          accessibilityLabel="Words the email contains"
          class="h-8 w-48 rounded-(--radius) border border-border bg-background px-2 text-[13.5px] text-foreground placeholder:text-faint"
        />
        <ChoiceMenu label="What happens" choices={rules().actions} chosen={action()} onChoose={action.set} />
        <View class="flex-1" />
        <Button label="Add rule" look="confirm" onPress={add} />
      </View>
      <If when={problem()}>
        {(text) => (
          <Text role="alert" class="px-1 text-[13px] text-destructive">
            {text()}
          </Text>
        )}
      </If>
    </View>
  );
}

function ChoiceMenu(props: { label: string; choices: RuleChoice[]; chosen: string; onChoose: (id: string) => void }) {
  const chosenName = () => props.choices.find((choice) => choice.id === props.chosen)?.name ?? "";
  return (
    <Menu
      popupClass="min-w-[200px] rounded-xl border border-border bg-card p-1.5 shadow-lg"
      offset={4}
      trigger={
        <View
          accessibilityLabel={`${props.label}: ${chosenName()}`}
          class="h-8 flex-row items-center gap-1 rounded-(--radius) border border-border bg-background px-2.5 hover:bg-hover"
        >
          <Text class="text-[13.5px] font-medium text-foreground">{chosenName().toLowerCase()}</Text>
          <Icon name="chevronDown" size={13} color="faint" />
        </View>
      }
    >
      <Each of={props.choices} key={(choice) => choice.id}>
        {(choice) => (
          <MenuItem
            onSelect={() => props.onChoose(choice().id)}
            class="h-8 flex-row items-center rounded-md px-2 hover:bg-hover focus:bg-hover"
          >
            <Text class="text-[13px] text-foreground">{choice().name}</Text>
          </MenuItem>
        )}
      </Each>
    </Menu>
  );
}

function RuleRowView(props: { rule: RuleRow }) {
  return (
    <View class="flex-row items-center gap-3 border-t border-border px-4 py-2.5 first:border-t-0">
      <View class="flex-1 gap-px">
        <Text class="text-[13.5px] text-foreground">{props.rule.when}</Text>
        <Text class="text-[12.5px] text-muted-foreground">{props.rule.then}</Text>
      </View>
      <Button label="Delete" look="quiet" hint="What the rule already did stays" onPress={() => removeRule(props.rule.ruleId)} />
    </View>
  );
}
