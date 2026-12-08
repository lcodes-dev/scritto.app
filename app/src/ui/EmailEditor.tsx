// The text of an email being written, with its styling and pictures: the quick
// reply under a conversation and the composer window use the same editor and
// buttons. Pictures sit in the text as data: URIs; the core sends them as
// inline parts. Other files dropped or pasted on the text become attachments.
import { Picker, signal, Text, View } from "nsh";
import {
  Button as BaseButton,
  command,
  createRichEditor,
  RichEditor,
  type RichCommand,
  type RichEditorSession,
  StarterKit,
} from "nsh/base";
import type { DraftAttachment } from "../core-types/DraftAttachment";
import { FileBadge } from "./Attachment";
import { Icon, type IconName } from "./Icon";

/** A file to put in an email: its name, MIME type and bytes. */
export type EmailFile = { name: string; type: string; data: Uint8Array };

export type EmailEditor = {
  session: RichEditorSession;
  isEmpty: () => boolean;
  isOn: (name: string) => boolean;
  run: (toRun: RichCommand) => void;
  /** Puts pictures in the text at the caret. */
  insertPictures: (files: EmailFile[]) => void;
};

/** Pictures larger than this on their longer side are scaled down when picked. */
const PICTURE_SIZE = 1600;

/** An editor that starts with `content` (plain text, a paragraph a line, or
 * HTML), the caret at its start. */
export function createEmailEditor(content = "", format: "text" | "html" = "text"): EmailEditor {
  const session = createRichEditor({ extensions: [StarterKit] });
  if (content) {
    session.setContent(content, format);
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
      return session.isEmpty && !session.getHTML().includes("<img");
    },
    isOn: (name) => {
      revision();
      return session.isActive(name, null);
    },
    run: (toRun) => {
      session.run(toRun);
      session.focus();
    },
    insertPictures: (files) => {
      for (const file of files) {
        session.run(command("setImage", { src: `data:${file.type};base64,${base64Of(file.data)}`, alt: file.name }));
      }
      session.focus();
    },
  };
}

export function isPicture(file: { type: string }) {
  return /^image\/(png|jpe?g|gif|webp)$/i.test(file.type);
}

/** Lets the person pick pictures, scaled down to a size that suits an email. */
export async function pickPictures(): Promise<EmailFile[]> {
  const picked = await Picker.pickImages({ multiple: true, maxDimension: PICTURE_SIZE, quality: 0.85 });
  return Promise.all(
    picked.map(async ({ file }) => ({ name: file.name, type: file.type, data: new Uint8Array(await file.arrayBuffer()) })),
  );
}

/** The text of an email: pictures pasted or dropped on it go in the text,
 * other files go to `onFiles`, to be attached. */
export function EmailTextEditor(props: {
  editor: EmailEditor;
  label: string;
  placeholder?: string;
  autoFocus?: boolean;
  class?: string;
  onChange?: () => void;
  onFiles: (files: EmailFile[]) => void;
}) {
  const take = (files: EmailFile[]) => {
    props.editor.insertPictures(files.filter(isPicture));
    const others = files.filter((file) => !isPicture(file));
    if (others.length > 0) props.onFiles(others);
  };
  return (
    <View
      onFileDrop={async (drop) => {
        const files = await Promise.all(
          drop.files
            .filter((file) => file.file !== null)
            .map(async (file) => ({ name: file.name, type: file.type, data: new Uint8Array(await file.file!.arrayBuffer()) })),
        );
        take(files);
      }}
    >
      <RichEditor
        editor={props.editor.session}
        accessibilityLabel={props.label}
        placeholder={props.placeholder}
        autoFocus={props.autoFocus}
        onChange={() => props.onChange?.()}
        onPasteFiles={({ paste }) => take(paste.files.map((file) => ({ name: file.name, type: file.mime, data: file.data })))}
        class={props.class ?? "min-h-[72px]"}
        classes={{
          caret: "bg-primary",
          placeholder: "text-faint",
          nodes: {
            paragraph: "py-0.5 text-[13.5px] leading-[21px] text-foreground",
            bulletList: "pl-5",
            orderedList: "pl-5",
            blockquote: "my-1 border-l-[3px] border-border pl-3",
            image: "my-1 max-w-full rounded-md",
          },
          marks: { bold: "font-semibold", italic: "italic", underline: "underline", strike: "line-through" },
          listMarker: "text-muted-foreground",
        }}
      />
    </View>
  );
}

/** Bold, italic, underline, strikethrough, lists, quote, then a picture and
 * files to attach. */
export function FormattingButtons(props: { editor: EmailEditor; onAttach: () => void }) {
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
      <View class="mx-1 h-4 w-px bg-border" />
      <EditorButton label="Insert a picture" icon="fileImage" onPress={async () => editor.insertPictures(await pickPictures())} />
      <EditorButton label="Attach files" icon="attachment" onPress={props.onAttach} />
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

/** Plain text as HTML paragraphs, a line each, as the editor reads plain text. */
export function textAsHtml(text: string) {
  return text
    .split("\n")
    .map((line) => `<p>${escapeHtml(line)}</p>`)
    .join("");
}

function escapeHtml(text: string) {
  return text.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
}

const BASE64 = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";

function base64Of(bytes: Uint8Array) {
  const parts: string[] = [];
  for (let index = 0; index < bytes.length; index += 3) {
    const [a, b, c] = [bytes[index], bytes[index + 1], bytes[index + 2]];
    parts.push(
      BASE64[a >> 2] +
        BASE64[((a & 3) << 4) | ((b ?? 0) >> 4)] +
        (b === undefined ? "=" : BASE64[((b & 15) << 2) | ((c ?? 0) >> 6)]) +
        (c === undefined ? "=" : BASE64[c & 63]),
    );
  }
  return parts.join("");
}

type DocNode = { type: string; text?: string; content?: DocNode[] };

/** The editor's document without `below` (the quote and signature, a
 * paragraph a line) at its end, or null when the end no longer is `below`. */
export function withoutBelow(session: RichEditorSession, below: string): DocNode | null {
  const doc = session.getJSON() as DocNode;
  const nodes = doc.content ?? [];
  const lines = below.split("\n");
  if (nodes.length < lines.length) return null;
  const tail = nodes.slice(nodes.length - lines.length);
  const tailIsBelow = tail.every((node, index) => node.type === "paragraph" && textOf(node) === lines[index]);
  if (!tailIsBelow) return null;
  const kept = nodes.slice(0, nodes.length - lines.length);
  return { ...doc, content: kept.length > 0 ? kept : [{ type: "paragraph" }] };
}

/** `doc` with `below` after it, a paragraph a line. */
export function withBelow(doc: DocNode, below: string): DocNode {
  const paragraphs = below
    .split("\n")
    .map((line): DocNode => (line ? { type: "paragraph", content: [{ type: "text", text: line }] } : { type: "paragraph" }));
  return { ...doc, content: [...(doc.content ?? []), ...paragraphs] };
}

function textOf(node: DocNode): string {
  return node.text ?? (node.content ?? []).map(textOf).join("");
}

/** The files attached to an email being written, each with a button to take it off. */
export function DraftAttachmentChips(props: { attachments: DraftAttachment[]; onRemove: (attachment: DraftAttachment) => void }) {
  return (
    <View class="flex-row flex-wrap gap-1.5">
      <Each of={props.attachments} key={(attachment) => attachment.attachmentId}>
        {(attachment) => (
          <View
            class="h-7 flex-row items-center gap-1.5 rounded-md border border-border bg-background pl-2 pr-0.5"
            style={{ flexShrink: 1, minWidth: 0 }}
          >
            <FileBadge name={attachment().fileName} size={18} />
            <Text class="text-[12.5px] text-foreground" style={{ flexShrink: 1, minWidth: 0 }}>
              {attachment().fileName}
            </Text>
            <Text class="text-[11.5px] text-faint">{attachment().sizeLabel}</Text>
            <BaseButton
              onPress={() => props.onRemove(attachment())}
              accessibilityLabel={`Remove ${attachment().fileName}`}
              tooltip="Remove"
              class="rounded p-1 hover:bg-hover"
            >
              <Icon name="close" size={12} />
            </BaseButton>
          </View>
        )}
      </Each>
    </View>
  );
}
