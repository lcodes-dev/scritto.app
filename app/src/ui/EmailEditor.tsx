// The text of an email being written, with its styling: the quick reply under
// a conversation and the composer window use the same editor and buttons.
import { signal, Text, View } from "nsh";
import {
  Button as BaseButton,
  command,
  createRichEditor,
  RichEditor,
  type RichCommand,
  type RichEditorSession,
  StarterKit,
} from "nsh/base";
import { Icon, type IconName } from "./Icon";

export type EmailEditor = {
  session: RichEditorSession;
  isEmpty: () => boolean;
  isOn: (name: string) => boolean;
  run: (toRun: RichCommand) => void;
};

/** An editor that starts with `text`, a paragraph for each line, the caret at its start. */
export function createEmailEditor(text = ""): EmailEditor {
  const session = createRichEditor({ extensions: [StarterKit] });
  if (text) {
    session.setContent(text);
    // Writing starts at the top, above the signature and the quote.
    session.run(command("setTextSelection", { position: 1 }));
  }
  // Goes up with every change, so the buttons show what is on at the caret.
  const revision = signal(0);
  session.on("transaction", () => revision.set(revision() + 1));
  return {
    session,
    isEmpty: () => {
      revision();
      return session.isEmpty;
    },
    isOn: (name) => {
      revision();
      return session.isActive(name, null);
    },
    run: (toRun) => {
      session.run(toRun);
      session.focus();
    },
  };
}

export function EmailTextEditor(props: {
  editor: EmailEditor;
  label: string;
  placeholder?: string;
  autoFocus?: boolean;
  class?: string;
  onChange?: () => void;
}) {
  return (
    <RichEditor
      editor={props.editor.session}
      accessibilityLabel={props.label}
      placeholder={props.placeholder}
      autoFocus={props.autoFocus}
      onChange={() => props.onChange?.()}
      class={props.class ?? "min-h-[72px]"}
      classes={{
        caret: "bg-primary",
        placeholder: "text-faint",
        nodes: {
          paragraph: "py-0.5 text-[13.5px] leading-[21px] text-foreground",
          bulletList: "pl-5",
          orderedList: "pl-5",
          blockquote: "my-1 border-l-[3px] border-border pl-3",
        },
        marks: { bold: "font-semibold", italic: "italic", underline: "underline", strike: "line-through" },
        listMarker: "text-muted-foreground",
      }}
    />
  );
}

/** Bold, italic, underline, strikethrough, lists and quote. */
export function FormattingButtons(props: { editor: EmailEditor }) {
  const editor = props.editor;
  return (
    <View class="flex-row items-center gap-0.5">
      <EditorButton label="Bold (⌘B)" text="B" textClass="font-bold" isOn={editor.isOn("bold")} onPress={() => editor.run(command("toggleBold"))} />
      <EditorButton label="Italic (⌘I)" text="I" textClass="italic" isOn={editor.isOn("italic")} onPress={() => editor.run(command("toggleItalic"))} />
      <EditorButton label="Underline (⌘U)" text="U" textClass="underline" isOn={editor.isOn("underline")} onPress={() => editor.run(command("toggleUnderline"))} />
      <EditorButton label="Strikethrough" text="S" textClass="line-through" isOn={editor.isOn("strike")} onPress={() => editor.run(command("toggleStrike"))} />
      <View class="mx-1 h-4 w-px bg-border" />
      <EditorButton label="Bullets" icon="list" isOn={editor.isOn("bulletList")} onPress={() => editor.run(command("toggleBulletList"))} />
      <EditorButton label="Numbered list" icon="listNumbered" isOn={editor.isOn("orderedList")} onPress={() => editor.run(command("toggleOrderedList"))} />
      <EditorButton label="Quote" icon="quote" isOn={editor.isOn("blockquote")} onPress={() => editor.run(command("toggleBlockquote"))} />
    </View>
  );
}

export function EditorButton(props: {
  label: string;
  text?: string;
  icon?: IconName;
  textClass?: string;
  isOn?: boolean;
  onPress: () => void;
}) {
  return (
    <BaseButton
      onPress={props.onPress}
      selected={props.isOn ?? false}
      accessibilityLabel={props.label}
      tooltip={props.label}
      class="h-7 min-w-7 items-center justify-center rounded-md px-1.5 hover:bg-hover selected:bg-selected"
    >
      <If when={props.icon}>{(icon) => <Icon name={icon()} size={15} color="muted-foreground" />}</If>
      <If when={props.text}>
        {(text) => <Text class={`text-[13px] text-muted-foreground ${props.textClass ?? ""}`}>{text()}</Text>}
      </If>
    </BaseButton>
  );
}

export function escapeHtml(text: string) {
  return text.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
}
