// Before anything else: the 7-day trial, or the licence key from buying on
// Creem (activated once for this computer). Also opened from the sidebar
// during the trial, to type the key.
import { type JSX, openUrl, Scroll, signal, Text, View } from "nsh";
import { enterLicence, licence, startTrial } from "../store";
import { Button } from "../ui/Button";
import { Field } from "../ui/Field";
import { headingFont, PageColumn, PageHeader, SectionLabel, WelcomeColumn, WelcomeHeading } from "../ui/Layout";

export function LicencePage() {
  const code = signal("");
  const problem = signal<string | null>(null);
  const isWaiting = signal(false);
  const whileWaiting = async (work: () => Promise<string | null>) => {
    if (isWaiting()) return;
    isWaiting.set(true);
    problem.set(await work());
    isWaiting.set(false);
  };
  const isFirstStart = () => licence().trialDaysLeft === null && !licence().hasTrialEnded;
  return (
    <Scroll class="flex-1">
      <If when={licence().trialDaysLeft !== null}>
        <PageHeader title="Licence" />
      </If>
      <Column isWelcome={isFirstStart()}>
        <If when={isFirstStart()}>
          <WelcomeHeading
            title="Welcome to Scritto"
            intro="Try everything free for 7 days. No account and no card: your mail stays on this computer."
          />
          <View class="flex-row pb-2">
            <Button
              label={isWaiting() ? "Starting…" : "Start the free trial"}
              look="confirm"
              onPress={() => whileWaiting(startTrial)}
            />
          </View>
          <SectionLabel text="Bought Scritto already?" />
        </If>
        <If when={licence().hasTrialEnded}>
          <Text role="header" class="pb-1 pt-10 text-[28px] font-semibold text-foreground" style={headingFont()}>
            Your trial has ended
          </Text>
          <Text class="pb-4 text-[15px] text-muted-foreground">
            Thanks for trying Scritto. Buy a licence to keep using it: one payment, yours to keep. Your mail and
            everything else stay on this computer.
          </Text>
        </If>
        <If when={licence().trialDaysLeft}>
          {(daysLeft) => (
            <Text class="pb-4 text-[15px] text-muted-foreground">
              {`${daysLeftText(daysLeft())} in your free trial. Bought a licence? Type the key from the email you got after buying, to keep Scritto.`}
            </Text>
          )}
        </If>
        <If when={licence().trialDaysLeft === null}>
          <Text class="pb-3 text-[13px] text-muted-foreground">Type the licence key from the email you got after buying Scritto.</Text>
        </If>
        <Field label="Licence key" value={code()} onChange={code.set} onSubmit={() => whileWaiting(() => enterLicence(code()))} />
        <If when={problem()}>
          {(text) => (
            <Text role="alert" class="pt-2 text-[13px] text-destructive">
              {text()}
            </Text>
          )}
        </If>
        <View class="flex-row items-center gap-2 pt-4">
          <View class="flex-1" />
          <Button label="Buy a licence" onPress={() => openUrl(licence().buyAddress)} />
          <Button
            label={isWaiting() ? "Checking…" : "Use this key"}
            look={isFirstStart() ? "bordered" : "confirm"}
            onPress={() => whileWaiting(() => enterLicence(code()))}
          />
        </View>
      </Column>
    </Scroll>
  );
}

function Column(props: { isWelcome: boolean; children?: JSX.Element }) {
  return (
    <If when={props.isWelcome} else={<PageColumn>{props.children}</PageColumn>}>
      <WelcomeColumn>{props.children}</WelcomeColumn>
    </If>
  );
}

export function daysLeftText(daysLeft: number) {
  return daysLeft === 1 ? "1 day left" : `${daysLeft} days left`;
}
