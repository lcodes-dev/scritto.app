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
import { Core } from "scritto-native";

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
  drag?: ReturnType<typeof createDragState>;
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
      onFileDragEnter={() => props.drag?.enter()}
      onFileDragLeave={() => props.drag?.leave()}
      onFileDrop={async (drop) => {
        props.drag?.end();
        take(await droppedFiles(drop));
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

/** What was written in a draft: its body without a reply's signature and quote. */
export function writtenPart(draft: { body: string; below: string }) {
  const tail = `\n${draft.below}`;
  return draft.below && draft.body.endsWith(tail) ? draft.body.slice(0, -tail.length) : draft.body;
}

/** A reply's signature and quote as HTML: quoted lines ("> ") in a blockquote
 * as mail apps draw them, the rest a paragraph a line. */
export function belowAsHtml(below: string): string {
  if (!below) return "";
  const lines = below.split("\n");
  let html = "";
  for (let index = 0; index < lines.length; ) {
    if (lines[index].startsWith(">")) {
      const quoted: string[] = [];
      while (index < lines.length && lines[index].startsWith(">")) {
        quoted.push(lines[index].replace(/^> ?/, ""));
        index += 1;
      }
      html += `<blockquote style="margin:0 0 0 .8ex;border-left:1px solid #ccc;padding-left:1ex">${belowAsHtml(quoted.join("\n"))}</blockquote>`;
    } else {
      html += lines[index] ? `<p>${escapeHtml(lines[index])}</p>` : "<br>";
      index += 1;
    }
  }
  return html;
}

/** A reply's signature and quote, folded behind "•••" as Gmail does: they are
 * sent below the text, and can be shown or left out. */
export function QuotedBelow(props: { below: string; onRemove: () => void }) {
  const isOpen = signal(false);
  return (
    <If when={props.below.trim()}>
      <View class="gap-1.5">
        <View class="flex-row items-center gap-1.5">
          <BaseButton
            onPress={() => isOpen.set(!isOpen())}
            accessibilityLabel={isOpen() ? "Hide the signature and quoted text" : "Show the signature and quoted text"}
            tooltip={isOpen() ? "Hide the signature and quoted text" : "Show the signature and quoted text"}
            class="h-5 items-center justify-center rounded-md bg-hover px-2 hover:bg-selected"
          >
            <Text class="text-[12px] font-bold leading-[12px] text-muted-foreground">•••</Text>
          </BaseButton>
          <If when={isOpen()}>
            <BaseButton onPress={props.onRemove} class="rounded-md px-1.5 py-0.5 hover:bg-hover">
              <Text class="text-[12px] text-muted-foreground">Don’t include</Text>
            </BaseButton>
          </If>
        </View>
        <If when={isOpen()}>
          <Text class="text-[13px] leading-[20px] text-muted-foreground">{props.below.replace(/^\n+/, "")}</Text>
        </If>
      </View>
    </If>
  );
}

/** The files dropped from the file manager (`file:` URLs on the desktops, the
 * files themselves on the web), read. */
export async function droppedFiles(drop: {
  uris: string[];
  mimeTypes: string[];
  files: { file: File | null; name: string; type: string }[];
}): Promise<EmailFile[]> {
  const fromWeb = await Promise.all(
    drop.files
      .filter((file) => file.file !== null)
      .map(async (file) => ({ name: file.name, type: file.type, data: new Uint8Array(await file.file!.arrayBuffer()) })),
  );
  const fromDesktop: EmailFile[] = [];
  drop.uris.forEach((uri, index) => {
    try {
      const name = decodeURIComponent(uri.split("/").pop() ?? "file");
      fromDesktop.push({ name, type: drop.mimeTypes[index] || typeOf(name), data: Core.readDroppedFile(uri) });
    } catch {
      // A folder, or a file that can't be read: left out.
    }
  });
  return [...fromWeb, ...fromDesktop];
}

function typeOf(name: string) {
  const extension = name.split(".").pop()?.toLowerCase() ?? "";
  const types: Record<string, string> = { png: "image/png", jpg: "image/jpeg", jpeg: "image/jpeg", gif: "image/gif", webp: "image/webp", pdf: "application/pdf" };
  return types[extension] ?? "application/octet-stream";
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

/** Whether files are being dragged over an email. Moving between the views
 * inside it (the drop strip appearing under the pointer among them) sends a
 * leave and an enter in either order, so it counts the views the files are
 * over, and only stops once none is left for a moment. */
export function createDragState() {
  const isDragging = signal(false);
  let viewsOver = 0;
  let leaveTimer: ReturnType<typeof setTimeout> | undefined;
  return {
    isDragging,
    enter: () => {
      viewsOver += 1;
      clearTimeout(leaveTimer);
      if (!isDragging()) isDragging.set(true);
    },
    leave: () => {
      viewsOver = Math.max(0, viewsOver - 1);
      clearTimeout(leaveTimer);
      leaveTimer = setTimeout(() => {
        if (viewsOver === 0) isDragging.set(false);
      }, 200);
    },
    end: () => {
      viewsOver = 0;
      clearTimeout(leaveTimer);
      isDragging.set(false);
    },
  };
}

/** Where files go to be attached, pictures too: while files are dragged over
 * the email, a strip saying so. */
export function AttachDropZone(props: {
  drag: ReturnType<typeof createDragState>;
  onFiles: (files: EmailFile[]) => void;
}) {
  const isOver = signal(false);
  return (
    <If when={props.drag.isDragging()}>
      <View
        onFileDragEnter={() => {
          props.drag.enter();
          isOver.set(true);
        }}
        onFileDragLeave={() => {
          props.drag.leave();
          isOver.set(false);
        }}
        onFileDrop={async (drop) => {
          isOver.set(false);
          props.drag.end();
          props.onFiles(await droppedFiles(drop));
        }}
        class={`h-14 flex-row items-center justify-center gap-2 rounded-lg border border-dashed ${isOver() ? "border-primary bg-primary-soft" : "border-border bg-background"}`}
      >
        <Icon name="attachment" size={15} color={isOver() ? "primary" : "muted-foreground"} />
        <Text class={`text-[12.5px] ${isOver() ? "text-primary" : "text-muted-foreground"}`}>
          Drop here to attach. Drop pictures on the text to put them in it.
        </Text>
      </View>
    </If>
  );
}
