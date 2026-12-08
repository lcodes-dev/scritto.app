// A file attached to an email, with its kind at a glance: a coloured badge
// with an icon (PDF red, documents blue, spreadsheets green, ...).
import { Text, token, View } from "nsh";
import { Button as BaseButton } from "nsh/base";
import { openAttachment } from "../store";
import { Icon, type IconName } from "./Icon";

/** `color`: a colour, or "primary" for the theme's own. */
type FileKind = { icon: IconName; color: string; label: string };

const KINDS: { extensions: string[]; kind: FileKind }[] = [
  { extensions: ["pdf"], kind: { icon: "fileText", color: "#E5484D", label: "PDF" } },
  { extensions: ["doc", "docx", "odt", "rtf", "pages"], kind: { icon: "fileText", color: "#2F6BFF", label: "Document" } },
  { extensions: ["xls", "xlsx", "ods", "csv", "numbers"], kind: { icon: "fileSheet", color: "#30A46C", label: "Spreadsheet" } },
  { extensions: ["ppt", "pptx", "odp", "key"], kind: { icon: "fileSlides", color: "#F76B15", label: "Presentation" } },
  {
    extensions: ["png", "jpg", "jpeg", "gif", "heic", "heif", "webp", "bmp", "tif", "tiff", "svg"],
    kind: { icon: "fileImage", color: "primary", label: "Image" },
  },
  { extensions: ["zip", "rar", "7z", "tar", "gz", "tgz"], kind: { icon: "fileArchive", color: "#A18072", label: "Archive" } },
  { extensions: ["mp3", "m4a", "wav", "aac", "ogg", "flac"], kind: { icon: "fileAudio", color: "#D6409F", label: "Audio" } },
  { extensions: ["mp4", "mov", "m4v", "avi", "mkv", "webm"], kind: { icon: "fileVideo", color: "#6E56CF", label: "Video" } },
  { extensions: ["ics"], kind: { icon: "calendar", color: "#0090FF", label: "Invitation" } },
  { extensions: ["eml", "msg"], kind: { icon: "mail", color: "#0090FF", label: "Email" } },
  { extensions: ["txt", "md"], kind: { icon: "fileText", color: "#8B8D98", label: "Text" } },
  {
    extensions: ["html", "htm", "json", "xml", "js", "ts", "py", "rs", "sh"],
    kind: { icon: "fileCode", color: "#12A594", label: "Code" },
  },
];

const OTHER_FILE: FileKind = { icon: "file", color: "#8B8D98", label: "File" };

function extensionOf(name: string) {
  const dot = name.lastIndexOf(".");
  return dot > 0 ? name.slice(dot + 1).toLowerCase() : "";
}

export function kindOf(name: string): FileKind {
  const extension = extensionOf(name);
  return KINDS.find((entry) => entry.extensions.includes(extension))?.kind ?? OTHER_FILE;
}

function FileBadge(props: { name: string; size: number }) {
  const kind = () => kindOf(props.name);
  return (
    <View
      class="shrink-0 items-center justify-center"
      style={{
        flexShrink: 0,
        width: props.size,
        height: props.size,
        borderRadius: props.size * 0.26,
        backgroundColor: kind().color === "primary" ? token("primary") : kind().color,
      }}
    >
      <Icon name={kind().icon} size={Math.round(props.size * 0.58)} color="primary-foreground" />
    </View>
  );
}

/** An open email's attachment: a card with its badge, name and kind; a
 * press saves it in Downloads and opens it. */
export function AttachmentCard(props: { name: string; messageId: string; index: number }) {
  const extension = () => extensionOf(props.name).toUpperCase();
  const kind = () => kindOf(props.name);
  return (
    <BaseButton
      onPress={() => openAttachment(props.messageId, props.index)}
      accessibilityLabel={`Open ${props.name}`}
      accessibilityHint="Saves it in Downloads and opens it"
      tooltip="Open (saves it in Downloads)"
      class="w-[248px] flex-row items-center gap-2.5 rounded-[12px] border border-border bg-background px-2.5 py-2 shadow-sm hover:border-ring hover:bg-hover"
    >
      <FileBadge name={props.name} size={36} />
      <View class="flex-1 gap-px">
        <Text class="line-clamp-1 text-[13px] font-medium text-foreground">{props.name}</Text>
        <Text class="line-clamp-1 text-[11.5px] text-muted-foreground">
          {extension() && kind().label !== extension() ? `${kind().label} · ${extension()}` : kind().label}
        </Text>
      </View>
    </BaseButton>
  );
}

/** A folded email's attachments: small pills, the first three and how many more. */
export function AttachmentPills(props: { names: string[]; messageId: string }) {
  const shown = () => props.names.slice(0, 3);
  const more = () => props.names.length - shown().length;
  return (
    <View class="flex-row flex-wrap items-center gap-1.5">
      <Each of={shown()}>
        {(name, index) => (
          <BaseButton
            onPress={() => openAttachment(props.messageId, index())}
            accessibilityLabel={`Open ${name()}`}
            tooltip="Open (saves it in Downloads)"
            class="max-w-[220px] flex-row items-center gap-1.5 overflow-hidden rounded-full border border-border bg-background py-[3px] pl-[3px] pr-2.5 hover:border-ring"
          >
            <FileBadge name={name()} size={18} />
            <Text class="line-clamp-1 text-[12px] font-medium text-foreground" style={{ flexShrink: 1, minWidth: 0 }}>{name()}</Text>
          </BaseButton>
        )}
      </Each>
      <If when={more() > 0}>
        <Text class="text-[12px] font-medium text-muted-foreground">{`+${more()} more`}</Text>
      </If>
    </View>
  );
}
