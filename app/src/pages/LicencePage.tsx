// Before anything else: the licence key from the email Creem sends after buying
// (activated once for this computer), and a link to buy one.
import { openUrl, Scroll, signal, Text, View } from "nsh";
import { enterLicence, licence } from "../store";
import { Button } from "../ui/Button";
import { Field } from "../ui/Field";
import { headingFont, PageColumn } from "../ui/Layout";

export function LicencePage() {
  const code = signal("");
  const problem = signal<string | null>(null);
  const isActivating = signal(false);
  const start = async () => {
    if (isActivating()) return;
    isActivating.set(true);
    problem.set(await enterLicence(code()));
    isActivating.set(false);
  };
  return (
    <Scroll class="flex-1">
      <PageColumn>
        <Text role="header" class="pb-1 pt-6 text-[28px] font-semibold text-foreground" style={headingFont()}>
          Welcome to Scritto
        </Text>
        <Text class="pb-4 text-[15px] text-muted-foreground">
          Type the licence key from the email you got after buying Scritto.
        </Text>
        <Field label="Licence key" value={code()} onChange={code.set} onSubmit={start} />
        <If when={problem()}>
          {(text) => (
            <Text role="alert" class="pt-2 text-[13px] text-destructive">
              {text()}
            </Text>
          )}
        </If>
        <View class="flex-row items-center gap-2 pt-4">
          <Text class="flex-1 text-[13px] text-muted-foreground">No licence yet?</Text>
          <Button label="Buy a licence" onPress={() => openUrl(licence().buyAddress)} />
          <Button label={isActivating() ? "Checking…" : "Start"} look="confirm" onPress={start} />
        </View>
      </PageColumn>
    </Scroll>
  );
}
