// Before anything else: the licence code from the email sent after buying,
// checked on this computer, and a link to buy one.
import { openUrl, Scroll, signal, Text, View } from "nsh";
import { enterLicenceCode, licence } from "../store";
import { Button } from "../ui/Button";
import { Field } from "../ui/Field";
import { headingFont, PageColumn } from "../ui/Layout";

export function LicencePage() {
  const code = signal("");
  const problem = signal<string | null>(null);
  const start = () => problem.set(enterLicenceCode(code()));
  return (
    <Scroll class="flex-1">
      <PageColumn>
        <Text role="header" class="pb-1 pt-6 text-[28px] font-semibold text-foreground" style={headingFont()}>
          Welcome to Scritto
        </Text>
        <Text class="pb-4 text-[15px] text-muted-foreground">
          Type the licence code from the email you got after buying Scritto.
        </Text>
        <Field label="Licence code" value={code()} onChange={code.set} onSubmit={start} />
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
          <Button label="Start" look="confirm" onPress={start} />
        </View>
      </PageColumn>
    </Scroll>
  );
}
