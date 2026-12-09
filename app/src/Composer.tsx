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
  addFilesToDraft,
  dockReply,
  startDraft,
} from "./store";
import { Button, PopupTrigger } from "./ui/Button";
import {
  createEmailEditor,
  DraftAttachmentChips,
  type EmailFile,
  EmailTextEditor,
  FormattingButtons,
  AttachDropZone,
  createDragState,
  belowAsHtml,
  droppedFiles,
  QuotedBelow,
  writtenPart,
} from "./ui/EmailEditor";
import { Icon } from "./ui/Icon";
import { MENU_POPUP_CLASS, TextMenuItem } from "./ui/TextMenuItem";

/** When Today reminds the person of an email nobody replied to. */
export const FOLLOW_UP_CHOICES = [
  { days: 0, label: "No reminder", shortLabel: "No follow-up" },
  { days: 1, label: "Remind me tomorrow if nobody replies", shortLabel: "Follow up tomorrow" },
  { days: 2, label: "Remind me in 2 days if nobody replies", shortLabel: "Follow up in 2 days" },
  { days: 3, label: "Remind me in 3 days if nobody replies", shortLabel: "Follow up in 3 days" },
  { days: 7, label: "Remind me in a week if nobody replies", shortLabel: "Follow up in a week" },
  { days: 14, label: "Remind me in 2 weeks if nobody replies", shortLabel: "Follow up in 2 weeks" },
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
  // A reply's signature and quote stay out of the text, folded below it.
  const below = signal(props.draft.below);
  const belowHtml = belowAsHtml(props.draft.below);
  const text =
    props.draft.bodyHtml && props.draft.bodyHtml.endsWith(belowHtml)
      ? createEmailEditor(props.draft.bodyHtml.slice(0, props.draft.bodyHtml.length - belowHtml.length), "html")
      : createEmailEditor(writtenPart(props.draft));
  const withBelow = (written: string) => (below() ? `${written}\n${below()}` : written);
  const changeText = () => {
    change({ body: withBelow(text.session.getText()) });
    saveDraftHtml(draftId, `${text.session.getHTML()}${belowAsHtml(below())}`);
  };
  const chooseSender = (senderAddressId: string) => {
    const bodyBefore = fields().body;
    change({ senderAddressId });
    // The core swaps the signature, in the text or in a reply's folded part.
    const draft = readDraftScreen(draftId);
    if (!draft || draft.body === bodyBefore) return;
    fields.set({ ...fields(), body: draft.body });
    if (below()) {
      below.set(draft.below);
    } else {
      text.session.setContent(draft.body);
    }
    saveDraftHtml(draftId, `${text.session.getHTML()}${belowAsHtml(below())}`);
  };
  const leaveOutBelow = () => {
    below.set("");
    changeText();
  };
  /** Moves the reply back under its conversation. */
  const backToQuickReply = () => {
    dockReply(props.draft.replyingToConversationId, { draftId, doc: text.session.getJSON() });
    Window.get("main")?.focus();
    close();
  };
  const drag = createDragState();
  const close = () => Window.get(windowIdOf(draftId))?.close();
  const send = () => {
    perform({ type: "sendDraft", draftId });
    close();
  };
  const attach = async () => {
    await attachFiles(draftId);
    attachments.set(readDraftScreen(draftId)?.attachments ?? []);
  };
  const attachDropped = (files: EmailFile[]) => {
    addFilesToDraft(draftId, files);
    attachments.set(readDraftScreen(draftId)?.attachments ?? []);
  };
  const senderLabel = () =>
    props.draft.senderChoices.find((choice) => choice.senderAddressId === fields().senderAddressId)?.label ?? "";
  const followUpLabel = () =>
    FOLLOW_UP_CHOICES.find((choice) => choice.days === fields().followUpAfterDays)?.label ?? "";

  return (
    <View
      class="flex-1"
      onFileDragEnter={drag.enter}
      onFileDragLeave={drag.leave}
      onFileDrop={async (drop) => {
        drag.end();
        attachDropped(await droppedFiles(drop));
      }}
    >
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
      <View class="flex-row items-center border-b border-border px-3 py-1">
        <FormattingButtons editor={text} onAttach={attach} />
        <View class="flex-1" />
        <If when={props.draft.replyingToConversationId}>
          <Button label="Back to quick reply" icon="back" look="quiet" onPress={backToQuickReply} />
        </If>
      </View>
      <Scroll class="flex-1 px-4 py-3">
        <EmailTextEditor
          editor={text}
          drag={drag}
          label="Message"
          autoFocus={fields().to !== ""}
          onChange={changeText}
          onFiles={attachDropped}
          class="min-h-[300px]"
        />
        <QuotedBelow below={below()} onRemove={leaveOutBelow} />
      </Scroll>
      <View class="px-4 pb-2">
        <AttachDropZone
          drag={drag}
          onFiles={attachDropped}
        />
      </View>
      <If when={attachments().length > 0}>
        <View class="px-4 pb-2">
          <DraftAttachmentChips
            attachments={attachments()}
            onRemove={(attachment) => {
              removeAttachment(attachment.attachmentId);
              attachments.set(attachments().filter((other) => other.attachmentId !== attachment.attachmentId));
            }}
          />
        </View>
      </If>
      <View class="h-[52px] flex-row items-center gap-1.5 border-t border-border px-4">
        <Button label="Send" look="confirm" onPress={send} hint="Undo is possible for a few seconds" />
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
