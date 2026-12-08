// Writing an email, in a window of its own. Everything typed is saved to the
// draft at once; Send puts it in the outbox, where Undo can still take it back.
import type { JSX } from "nsh";
import { Scroll, signal, Text, View } from "nsh";
import { Button as BaseButton, Input, Menu } from "nsh/base";
import { Window } from "nsh/desktop";
import type { DraftChanges } from "./core-types/DraftChanges";
import type { DraftScreen } from "./core-types/DraftScreen";
import type { NewDraft } from "./core-types/NewDraft";
import {
  attachFiles,
  discardDraft,
  hasAccounts,
  licence,
  perform,
  readDraftScreen,
  removeAttachment,
  saveDraft,
  saveDraftHtml,
  startDraft,
} from "./store";
import { Button, PopupTrigger } from "./ui/Button";
import { createEmailEditor, EmailTextEditor, FormattingButtons } from "./ui/EmailEditor";
import { Icon } from "./ui/Icon";
import { MENU_POPUP_CLASS, TextMenuItem } from "./ui/TextMenuItem";

const FOLLOW_UP_CHOICES = [
  { days: 0, label: "No reminder" },
  { days: 3, label: "Remind me in 3 days if nobody replies" },
  { days: 7, label: "Remind me in a week if nobody replies" },
];

export function writeEmail(newDraft: NewDraft) {
  openComposer(startDraft(newDraft));
}

/** Links come from other apps, so only mailto: links are taken, and only once Scritto is set up. */
export function writeEmailFromLink(link: string) {
  if (!link.toLowerCase().startsWith("mailto:") || !licence().isLicensed || !hasAccounts()) return;
  writeEmail({ type: "mailto", link });
}

export function openComposer(draftId: string) {
  Window.open(() => <Composer draftId={draftId} />, {
    id: windowIdOf(draftId),
    title: "New email",
    defaultSize: { width: 680, height: 620 },
  });
}

/** Undo, which also brings back the composer of an email whose Send was undone. */
export function undoLastAction() {
  const result = perform({ type: "undoLastAction" });
  if (result.draftToReopen) openComposer(result.draftToReopen);
}

function windowIdOf(draftId: string) {
  return `draft-${draftId}`;
}

function Composer(props: { draftId: string }) {
  const draft = readDraftScreen(props.draftId);
  return (
    <View class="flex-1 bg-card">
      <If when={draft} else={<Text class="p-6 text-muted-foreground">This email was sent or discarded.</Text>}>
        {(draft) => <ComposerFields draft={draft()} />}
      </If>
    </View>
  );
}

function ComposerFields(props: { draft: DraftScreen }) {
  const draftId = props.draft.draftId;
  const fields = signal<DraftChanges>({
    senderAddressId: props.draft.senderAddressId,
    to: props.draft.to,
    cc: props.draft.cc,
    bcc: props.draft.bcc,
    subject: props.draft.subject,
    body: props.draft.body,
    followUpAfterDays: props.draft.followUpAfterDays,
  });
  const attachments = signal(props.draft.attachments);
  const showsCcAndBcc = signal(props.draft.cc !== "" || props.draft.bcc !== "");

  const change = (changes: Partial<DraftChanges>) => {
    fields.set({ ...fields(), ...changes });
    saveDraft(draftId, fields());
  };
  const text = createEmailEditor(props.draft.body);
  const changeText = () => {
    change({ body: text.session.getText() });
    saveDraftHtml(draftId, text.session.getHTML());
  };
  const chooseSender = (senderAddressId: string) => {
    change({ senderAddressId });
    // The core swaps the signature: show the body with the new one.
    const body = readDraftScreen(draftId)?.body ?? fields().body;
    if (body !== fields().body) {
      fields.set({ ...fields(), body });
      text.session.setContent(body);
      saveDraftHtml(draftId, text.session.getHTML());
    }
  };
  const close = () => Window.get(windowIdOf(draftId))?.close();
  const send = () => {
    perform({ type: "sendDraft", draftId });
    close();
  };
  const attach = async () => {
    await attachFiles(draftId);
    attachments.set(readDraftScreen(draftId)?.attachments ?? []);
  };
  const senderLabel = () =>
    props.draft.senderChoices.find((choice) => choice.senderAddressId === fields().senderAddressId)?.label ?? "";
  const followUpLabel = () =>
    FOLLOW_UP_CHOICES.find((choice) => choice.days === fields().followUpAfterDays)?.label ?? "";

  return (
    <View class="flex-1">
      <If when={props.draft.sendProblem}>
        {(problem) => (
          <View role="alert" class="flex-row items-center gap-2 bg-warn-soft px-4 py-2">
            <Icon name="warning" size={15} color="warn" />
            <Text class="flex-1 text-[12.5px] text-foreground">{`Not sent: ${problem()}`}</Text>
          </View>
        )}
      </If>
      <FieldRow label="From">
        <Menu
          popupClass={`${MENU_POPUP_CLASS} min-w-[280px]`}
          offset={4}
          trigger={
            <View accessibilityLabel={`From ${senderLabel()}`} class="h-7 flex-row items-center gap-1 rounded-md px-1">
              <Text class="text-[13.5px] text-foreground">{senderLabel()}</Text>
              <Icon name="chevronDown" size={13} color="faint" />
            </View>
          }
        >
          <Each of={props.draft.senderChoices} key={(choice) => choice.senderAddressId}>
            {(choice) => (
              <TextMenuItem label={choice().label} onSelect={() => chooseSender(choice().senderAddressId)} />
            )}
          </Each>
        </Menu>
      </FieldRow>
      <FieldRow label="To">
        <AddressInput label="To" value={fields().to} onChange={(to) => change({ to })} autoFocus={fields().to === ""} />
        <If when={!showsCcAndBcc()}>
          <BaseButton onPress={() => showsCcAndBcc.set(true)} class="rounded-md px-1.5 py-0.5 hover:bg-hover">
            <Text class="text-[12.5px] text-muted-foreground">Cc Bcc</Text>
          </BaseButton>
        </If>
      </FieldRow>
      <If when={showsCcAndBcc()}>
        <FieldRow label="Cc">
          <AddressInput label="Cc" value={fields().cc} onChange={(cc) => change({ cc })} />
        </FieldRow>
        <FieldRow label="Bcc">
          <AddressInput label="Bcc" value={fields().bcc} onChange={(bcc) => change({ bcc })} />
        </FieldRow>
      </If>
      <FieldRow label="Subject">
        <Input
          value={fields().subject}
          onChange={({ value }) => change({ subject: value })}
          accessibilityLabel="Subject"
          class="h-8 flex-1 text-[13.5px] font-semibold text-foreground"
        />
      </FieldRow>
      <Scroll class="flex-1 px-4 py-3">
        <EmailTextEditor
          editor={text}
          label="Message"
          autoFocus={fields().to !== ""}
          onChange={changeText}
          class="min-h-[380px]"
        />
      </Scroll>
      <If when={attachments().length > 0}>
        <View class="flex-row flex-wrap gap-1.5 px-4 pb-2">
          <Each of={attachments()} key={(attachment) => attachment.attachmentId}>
            {(attachment) => (
              <View class="flex-row items-center gap-1.5 rounded-(--radius) border border-border bg-background py-1 pl-2.5 pr-1">
                <Icon name="attachment" size={13} />
                <Text class="text-[12.5px] text-foreground">{attachment().fileName}</Text>
                <Text class="text-xs text-faint">{attachment().sizeLabel}</Text>
                <BaseButton
                  onPress={() => {
                    removeAttachment(attachment().attachmentId);
                    attachments.set(attachments().filter((other) => other.attachmentId !== attachment().attachmentId));
                  }}
                  accessibilityLabel={`Remove ${attachment().fileName}`}
                  class="rounded p-0.5 hover:bg-hover"
                >
                  <Icon name="close" size={12} />
                </BaseButton>
              </View>
            )}
          </Each>
        </View>
      </If>
      <View class="flex-row items-center border-t border-border px-3 py-1">
        <FormattingButtons editor={text} />
      </View>
      <View class="h-[52px] flex-row items-center gap-1.5 border-t border-border px-4">
        <Button label="Send" look="confirm" onPress={send} hint="Undo is possible for a few seconds" />
        <Button label="Attach" icon="attachment" look="quiet" onPress={attach} />
        <Menu
          popupClass={`${MENU_POPUP_CLASS} min-w-[300px]`}
          placement="top"
          offset={4}
          trigger={<PopupTrigger label={followUpLabel()} icon="later" look="quiet" />}
        >
          <Each of={FOLLOW_UP_CHOICES}>
            {(choice) => (
              <TextMenuItem label={choice().label} onSelect={() => change({ followUpAfterDays: choice().days })} />
            )}
          </Each>
        </Menu>
        <View class="flex-1" />
        <Button
          label="Discard"
          icon="trash"
          look="quiet"
          onPress={() => {
            discardDraft(draftId);
            close();
          }}
        />
      </View>
    </View>
  );
}

function FieldRow(props: { label: string; children: JSX.Element }) {
  return (
    <View class="min-h-10 flex-row items-center gap-2 border-b border-border px-4">
      <Text class="w-14 text-[13px] text-faint">{props.label}</Text>
      {props.children}
    </View>
  );
}

function AddressInput(props: { label: string; value: string; onChange: (value: string) => void; autoFocus?: boolean }) {
  return (
    <Input
      value={props.value}
      onChange={({ value }) => props.onChange(value)}
      autoFocus={props.autoFocus}
      placeholder="Name <address>, …"
      accessibilityLabel={props.label}
      class="h-8 flex-1 text-[13.5px] text-foreground placeholder:text-faint"
    />
  );
}
