// A note in the native rich text editor: headings, bullets, checklists, bold,
// italic and highlight. It saves a moment after each change; its to-do lines
// show under it as the to-dos they became.
import { cleanup, Scroll, signal, Text, View } from "nsh";
import {
  Button as BaseButton,
  command,
  createRichEditor,
  RichEditor,
  type RichCommand,
  StarterKit,
} from "nsh/base";
import type { NoteDetail } from "./core-types/NoteDetail";
import { perform, saveNote, showConversation, showTodo } from "./store";
import { Button } from "./ui/Button";
import { Icon, type IconName } from "./ui/Icon";
import { headingFont } from "./ui/Layout";

const SAVE_AFTER_MILLISECONDS = 400;

export function NoteEditor(props: { note: NoteDetail }) {
  const noteId = props.note.noteId;
  const editor = createRichEditor({
    extensions: [StarterKit],
    doc: JSON.parse(props.note.document),
  });
  // Goes up with every change, so the toolbar shows what is on at the caret.
  const revision = signal(0);
  editor.on("transaction", () => revision.set(revision() + 1));

  let saveTimer: ReturnType<typeof setTimeout> | undefined;
  const saveNow = () => {
    clearTimeout(saveTimer);
    saveTimer = undefined;
    saveNote(noteId, JSON.stringify(editor.doc));
  };
  const saveSoon = () => {
    clearTimeout(saveTimer);
    saveTimer = setTimeout(saveNow, SAVE_AFTER_MILLISECONDS);
  };
  cleanup(() => {
    if (saveTimer !== undefined) saveNow();
  });

  const isOn = (name: string, attributes?: Record<string, unknown>) => {
    revision();
    return editor.isActive(name, attributes ?? null);
  };
  const run = (toRun: RichCommand) => {
    editor.run(toRun);
    editor.focus();
  };
  const note = () => props.note;

  return (
    <View class="flex-1 gap-3 px-5 pb-4 pt-5">
      <If when={note().email}>
        {(email) => (
          <View class="flex-row">
            <BaseButton
              onPress={() => showConversation(email().conversationId)}
              accessibilityLabel={`Open the email ${email().subject}`}
              class="h-7 flex-row items-center gap-1.5 rounded-md border border-border px-2 hover:bg-hover"
            >
              <Icon name="mail" size={13} color="primary" />
              <Text class="line-clamp-1 text-[12.5px] text-foreground">{`${email().senderName} · ${email().subject}`}</Text>
            </BaseButton>
          </View>
        )}
      </If>
      <View class="flex-row items-center gap-0.5 self-start rounded-[10px] border border-border bg-background p-0.5">
        <ToolButton label="Heading" text="H" isOn={isOn("heading", { level: 2 })} onPress={() => run(command("toggleHeading", { level: 2 }))} />
        <ToolButton label="Body text" text="Aa" isOn={isOn("paragraph")} onPress={() => run(command("setParagraph"))} />
        <View class="mx-1 h-4 w-px bg-border" />
        <ToolButton label="Bullets" icon="list" isOn={isOn("bulletList")} onPress={() => run(command("toggleBulletList"))} />
        <ToolButton label="Checklist" icon="todo" isOn={isOn("taskList")} onPress={() => run(command("toggleTaskList"))} />
        <View class="mx-1 h-4 w-px bg-border" />
        <ToolButton label="Bold" text="B" isOn={isOn("bold")} onPress={() => run(command("toggleBold"))} />
        <ToolButton label="Italic" text="I" isOn={isOn("italic")} onPress={() => run(command("toggleItalic"))} />
        <ToolButton label="Highlight" text="H" isHighlight isOn={isOn("highlight")} onPress={() => run(command("toggleHighlight"))} />
      </View>
      <Scroll class="flex-1">
        <RichEditor
          editor={editor}
          onChange={saveSoon}
          onBlur={() => saveTimer !== undefined && saveNow()}
          accessibilityLabel="Note"
          placeholders={{ heading: "Title", paragraph: "Write, or start a line with “TODO:”" }}
          class="min-h-[240px]"
          classes={{
            content: "pb-6",
            caret: "bg-primary",
            placeholder: "text-faint",
            nodes: {
              paragraph: "py-0.5 text-[14.5px] leading-[22px] text-foreground",
              "heading[level=1]": "pb-2 text-[24px] font-semibold text-foreground",
              "heading[level=2]": "pb-1 pt-3 text-[17px] font-semibold text-foreground",
              "heading[level=3]": "pt-2 text-[15px] font-semibold text-foreground",
              bulletList: "pl-5",
              orderedList: "pl-5",
              taskItem: "gap-2 py-0.5",
              blockquote: "my-2 rounded-r-lg border-l-[3px] border-primary bg-primary-soft px-3 py-2",
            },
            marks: {
              bold: "font-semibold",
              italic: "italic",
              highlight: "bg-warn-soft",
            },
            listMarker: "text-muted-foreground",
            taskCheckbox: "mt-[3px] h-4 w-4 rounded-full border-[1.5px] border-faint checked:border-primary checked:bg-primary",
            taskCheckmark: "text-[10px] text-primary-foreground",
          }}
          styles={{ nodes: { "heading[level=1]": headingFont(), "heading[level=2]": headingFont() } }}
        />
        <If when={note().todos.length > 0}>
          <View class="gap-1 rounded-xl border border-border bg-background p-3">
            <View class="flex-row items-center gap-1.5 pb-1">
              <Icon name="todo" size={13} color="faint" />
              <Text class="text-xs font-semibold text-muted-foreground">{`In your To-do list  ${note().todos.length}`}</Text>
            </View>
            <Each of={note().todos} key={(todo) => todo.todoId}>
              {(todo) => (
                <View class="flex-row items-center gap-2">
                  <Text class={`flex-1 text-[13px] ${todo().isDone ? "text-faint line-through" : "text-foreground"}`}>
                    {todo().title}
                  </Text>
                  <Button
                    label={`Open the to-do ${todo().title}`}
                    shortLabel="Open"
                    look="quiet"
                    onPress={() => showTodo(todo().todoId)}
                  />
                </View>
              )}
            </Each>
          </View>
        </If>
      </Scroll>
      <View class="flex-row items-center border-t border-border pt-2.5">
        <Text class="flex-1 text-xs text-muted-foreground">{`Changed ${note().changedLabel}`}</Text>
        <Button label="Delete" icon="trash" look="danger" onPress={() => perform({ type: "deleteNote", noteId })} />
      </View>
    </View>
  );
}

function ToolButton(props: {
  label: string;
  text?: string;
  icon?: IconName;
  isHighlight?: boolean;
  isOn: boolean;
  onPress: () => void;
}) {
  return (
    <BaseButton
      onPress={props.onPress}
      selected={props.isOn}
      accessibilityLabel={props.label}
      tooltip={props.label}
      class="h-7 min-w-7 items-center justify-center rounded-md px-1.5 hover:bg-hover selected:bg-selected"
    >
      <If when={props.icon}>{(icon) => <Icon name={icon()} size={15} color="foreground" />}</If>
      <If when={props.text}>
        {(text) => (
          <Text
            class={`text-[13px] font-semibold text-foreground ${props.label === "Italic" ? "italic" : ""} ${
              props.isHighlight ? "rounded-[3px] bg-warn-soft px-1" : ""
            }`}
          >
            {text()}
          </Text>
        )}
      </If>
    </BaseButton>
  );
}
