// Adding a mail account: pick the provider, then sign in. Gmail and Outlook
// sign in in the browser; the others take an (app-specific) password checked
// with the server before the account is saved. Old mail can also come in
// from Thunderbird.
import { openUrl, Scroll, signal, Text, View } from "nsh";
import { Button as BaseButton } from "nsh/base";
import { addPasswordAccount, importFromThunderbird, signInInBrowser, tryWithDemoMail } from "../store";
import { Button } from "../ui/Button";
import { Field } from "../ui/Field";
import { Icon } from "../ui/Icon";
import { Card, headingFont, PageColumn, PageHeader, SectionLabel } from "../ui/Layout";

type Provider = "gmail" | "outlook" | "icloud" | "fastmail" | "proton" | "imap";
type BrowserProvider = "gmail" | "outlook";

const PROVIDERS: { provider: Provider; name: string; detail: string }[] = [
  { provider: "gmail", name: "Gmail", detail: "Sign in with Google in your browser" },
  { provider: "outlook", name: "Outlook", detail: "Sign in with Microsoft in your browser" },
  { provider: "icloud", name: "iCloud", detail: "With an app-specific password" },
  { provider: "fastmail", name: "Fastmail", detail: "With an API token" },
  { provider: "proton", name: "Proton Mail", detail: "Through Proton Mail Bridge on this computer" },
  { provider: "imap", name: "Other mail account", detail: "Any provider with IMAP" },
];

const PASSWORD_HINTS: Record<Provider, string> = {
  gmail: "",
  outlook: "",
  icloud: "Make an app-specific password at account.apple.com, under Sign-In and Security.",
  fastmail:
    "Make an API token in Fastmail under Settings, Privacy & Security, API tokens. Give it access to mail and to sending email.",
  proton:
    "Open Proton Mail Bridge, pick your account and copy the password it shows for mail apps. Bridge must keep running for Scritto to get your mail.",
  imap: "Your mail provider can tell you its IMAP and SMTP servers. Scritto always connects securely.",
};

/** On the first start (`isWelcome`) it greets the person and also offers demo mail. */
export function AddAccountPage(props: { isWelcome: boolean }) {
  const chosenProvider = signal<Provider | null>(null);
  return (
    <View class="flex-1">
      <If when={!props.isWelcome}>
        <PageHeader title="Add an account" />
      </If>
      <Scroll class="flex-1">
        <PageColumn>
          <If when={props.isWelcome}>
            <Text role="header" class="pb-1 pt-6 text-[28px] font-semibold text-foreground" style={headingFont()}>
              Welcome to Scritto
            </Text>
            <Text class="pb-2 text-[15px] text-muted-foreground">
              Your mail stays on this computer, searchable and readable offline. Add an account to start.
            </Text>
          </If>
          <If
            when={chosenProvider()}
            else={<ProviderList onChoose={(provider) => chosenProvider.set(provider)} isWelcome={props.isWelcome} />}
          >
            {(provider) => (
              <If
                when={provider() === "gmail" || provider() === "outlook"}
                else={<PasswordForm provider={provider()} onBack={() => chosenProvider.set(null)} />}
              >
                <BrowserSignIn provider={provider() as BrowserProvider} onBack={() => chosenProvider.set(null)} />
              </If>
            )}
          </If>
        </PageColumn>
      </Scroll>
    </View>
  );
}

function ProviderList(props: { onChoose: (provider: Provider) => void; isWelcome: boolean }) {
  const isImporting = signal(false);
  const importProblem = signal<string | null>(null);
  async function bringInThunderbirdMail() {
    if (isImporting()) return;
    isImporting.set(true);
    importProblem.set(await importFromThunderbird());
    isImporting.set(false);
  }
  return (
    <View>
      <SectionLabel text="Choose your mail provider" />
      <Card>
        <Each of={PROVIDERS} key={(choice) => choice.provider}>
          {(choice) => (
            <ChoiceRow
              name={choice().name}
              detail={choice().detail}
              onPress={() => props.onChoose(choice().provider)}
            />
          )}
        </Each>
      </Card>
      <SectionLabel text="Or bring in old mail" />
      <Card>
        <ChoiceRow
          name="Thunderbird"
          detail={isImporting() ? "Bringing in its mail…" : "Its Local Folders, kept as an archived account"}
          onPress={bringInThunderbirdMail}
        />
      </Card>
      <If when={importProblem()}>
        {(text) => (
          <Text role="alert" class="px-1 pt-2 text-[13px] text-destructive">
            {text()}
          </Text>
        )}
      </If>
      <If when={props.isWelcome}>
        <View class="flex-row items-center gap-3 pt-6">
          <Text class="flex-1 text-[13px] text-muted-foreground">Just looking around? Try Scritto with made-up mail.</Text>
          <Button label="Try with demo mail" onPress={tryWithDemoMail} />
        </View>
      </If>
    </View>
  );
}

function ChoiceRow(props: { name: string; detail: string; onPress: () => void }) {
  return (
    <BaseButton
      onPress={props.onPress}
      accessibilityLabel={`${props.name}, ${props.detail}`}
      class="flex-row items-center gap-3 border-t border-border px-4 py-2.5 first:border-t-0 hover:bg-hover focus-visible:bg-selected"
    >
      <Icon name="mail" />
      <View class="flex-1 gap-px">
        <Text class="text-[13.5px] font-semibold text-foreground">{props.name}</Text>
        <Text class="text-[12.5px] text-muted-foreground">{props.detail}</Text>
      </View>
    </BaseButton>
  );
}

function PasswordForm(props: { provider: Provider; onBack: () => void }) {
  const emailAddress = signal("");
  const password = signal("");
  const imapHost = signal("");
  const imapPort = signal("993");
  const smtpHost = signal("");
  const smtpPort = signal("465");
  const isChecking = signal(false);
  const problem = signal<string | null>(null);
  const providerName = PROVIDERS.find((choice) => choice.provider === props.provider)?.name ?? "";

  async function addAccount() {
    if (isChecking()) return;
    isChecking.set(true);
    problem.set(null);
    problem.set(
      await addPasswordAccount({
        provider: props.provider,
        emailAddress: emailAddress(),
        password: password(),
        imapHost: imapHost(),
        imapPort: Number(imapPort()) || 993,
        smtpHost: smtpHost(),
        smtpPort: Number(smtpPort()) || 465,
      }),
    );
    isChecking.set(false);
  }

  return (
    <View class="gap-3">
      <SectionLabel text={providerName} />
      <Field label="Email address" value={emailAddress()} onChange={emailAddress.set} placeholder="you@example.com" />
      <Field
        label={props.provider === "fastmail" ? "API token" : "Password"}
        value={password()}
        onChange={password.set}
        masked
        onSubmit={addAccount}
      />
      <If when={props.provider === "imap"}>
        <View class="flex-row gap-3">
          <View class="flex-1">
            <Field label="IMAP server" value={imapHost()} onChange={imapHost.set} placeholder="imap.example.com" />
          </View>
          <View class="w-24">
            <Field label="IMAP port" value={imapPort()} onChange={imapPort.set} />
          </View>
        </View>
        <View class="flex-row gap-3">
          <View class="flex-1">
            <Field label="SMTP server" value={smtpHost()} onChange={smtpHost.set} placeholder="smtp.example.com" />
          </View>
          <View class="w-24">
            <Field label="SMTP port" value={smtpPort()} onChange={smtpPort.set} />
          </View>
        </View>
      </If>
      <Text class="text-[12.5px] text-muted-foreground">{PASSWORD_HINTS[props.provider]}</Text>
      <If when={problem()}>
        {(text) => (
          <Text role="alert" class="text-[13px] text-destructive">
            {text()}
          </Text>
        )}
      </If>
      <View class="flex-row justify-end gap-2 pt-2">
        <Button label="Back" onPress={props.onBack} />
        <Button label={isChecking() ? "Checking…" : "Add account"} look="confirm" onPress={addAccount} />
      </View>
    </View>
  );
}

function BrowserSignIn(props: { provider: BrowserProvider; onBack: () => void }) {
  const isWaiting = signal(false);
  const problem = signal<string | null>(null);
  const company = props.provider === "gmail" ? "Google" : "Microsoft";

  async function signIn() {
    isWaiting.set(true);
    problem.set(await signInInBrowser(props.provider, openUrl));
    isWaiting.set(false);
  }

  return (
    <View class="gap-3">
      <SectionLabel text={props.provider === "gmail" ? "Gmail" : "Outlook"} />
      <Text class="text-[13.5px] text-foreground">
        {isWaiting()
          ? `Waiting for you to sign in to ${company} in your browser…`
          : `${company}'s sign-in page opens in your browser. Scritto never sees your password.`}
      </Text>
      <If when={problem()}>
        {(text) => (
          <Text role="alert" class="text-[13px] text-destructive">
            {text()}
          </Text>
        )}
      </If>
      <View class="flex-row justify-end gap-2 pt-2">
        <Button label="Back" onPress={props.onBack} />
        <If when={!isWaiting()}>
          <Button label="Continue in the browser" look="confirm" onPress={signIn} />
        </If>
      </View>
    </View>
  );
}
