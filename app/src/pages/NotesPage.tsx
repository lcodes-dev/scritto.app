// Notes: the list, newest first, in a narrow column, with the picked note open
// as a page beside it. A note's checklist items and "TODO:" lines are to-dos, listed
// under it, and a note about an email links back to it.
import { Scroll, Text, View } from "nsh";
import { Button as BaseButton, Input } from "nsh/base";
import type { NoteRow } from "../core-types/NoteRow";
import { NoteEditor } from "../NoteEditor";
import { notes, noteSearch, searchNotes, showNote, shownNote, startNote } from "../store";
import { Button } from "../ui/Button";
import { Icon } from "../ui/Icon";
import { PageHeader } from "../ui/Layout";

export function NotesPage() {
  return (
    <View class="flex-1">
      <PageHeader title="Notes">
        <Button label="New note" shortLabel="Note" icon="add" onPress={() => startNote(null, "")} />
      </PageHeader>
      <View class="flex-1 flex-row">
        <Scroll class="w-[300px] border-r border-border max-[860px]:flex-1 max-[860px]:border-r-0">
          <View class="gap-0.5 px-2.5 pb-10 pt-3">
            <View class="mb-1 h-9 flex-row items-center gap-2 rounded-(--radius) border border-border bg-card px-3 shadow-sm">
              <Icon name="search" size={16} color="faint" />
              <Input
                value={noteSearch()}
                onChange={({ value }) => searchNotes(value)}
                placeholder="Search notes"
                accessibilityLabel="Search notes"
                class="h-8 flex-1 text-[13.5px] text-foreground placeholder:text-faint"
              />
            </View>
            <Each of={notes().groups} key={(group) => group.title}>
              {(group) => (
                <View>
                  <Text role="header" class="px-2.5 pb-1 pt-4 text-xs font-medium text-faint">
                    {group().title}
                  </Text>
                  <Each of={group().rows} key={(row) => row.noteId}>
                    {(row) => <NoteRowView row={row()} />}
                  </Each>
                </View>
              )}
            </Each>
            <If when={notes().groups.length === 0}>
              <Text class="py-10 text-center text-[13px] text-muted-foreground">
                {noteSearch() ? "No note has these words." : "No notes yet. Start one with New note, or from an email."}
              </Text>
            </If>
          </View>
        </Scroll>
        <View class="flex-1 max-[860px]:hidden">
          {/* Keyed by the note, so the editor starts over when another one is picked. */}
          <Each of={shownNote() ? [shownNote()!] : []} key={(note) => note.noteId}>
            {(note) => (
              <Scroll class="flex-1">
                <View class="w-full max-w-[740px] self-center px-8 pb-10 pt-7">
                  <View class="rounded-(--radius-card) border border-border bg-card shadow-sm">
                    <NoteEditor note={note()} />
                  </View>
                </View>
              </Scroll>
            )}
          </Each>
          <If when={!shownNote()}>
            <View class="flex-1 items-center justify-center gap-1.5 px-10">
              <Icon name="note" size={26} color="faint" />
              <Text class="text-[14px] font-semibold text-foreground">Pick a note</Text>
              <Text class="text-center text-[13px] text-muted-foreground">
                Checklist items and lines starting with “TODO:” show up in To-do on their own.
              </Text>
            </View>
          </If>
        </View>
      </View>
    </View>
  );
}

function NoteRowView(props: { row: NoteRow }) {
  const row = () => props.row;
  const selected = () => shownNote()?.noteId === row().noteId;
  return (
    <BaseButton
      onPress={() => showNote(row().noteId)}
      selected={selected()}
      accessibilityLabel={row().title}
      class="gap-0.5 rounded-(--radius) border border-transparent px-2.5 py-2 hover:bg-hover selected:border-border selected:bg-card selected:shadow-sm"
    >
      <View class="flex-row items-center gap-2">
        <Text class="line-clamp-1 flex-1 text-[13.5px] font-medium text-foreground">{row().title}</Text>
        <Text class="text-xs text-faint">{row().timeLabel}</Text>
      </View>
      <If when={row().preview}>
        <Text class="line-clamp-1 text-[12.5px] text-muted-foreground">{row().preview}</Text>
      </If>
      <If when={row().emailSender || row().todosLabel}>
        <View class="flex-row items-center gap-2.5 pt-0.5">
          <If when={row().emailSender}>
            <View class="flex-row items-center gap-1">
              <Icon name="mail" size={12} color="primary" />
              <Text class="text-xs text-primary-soft-foreground">{row().emailSender}</Text>
            </View>
          </If>
          <If when={row().todosLabel}>
            <View class="flex-row items-center gap-1">
              <Icon name="todo" size={12} color="faint" />
              <Text class="text-xs text-muted-foreground">{row().todosLabel}</Text>
            </View>
          </If>
        </View>
      </If>
    </BaseButton>
  );
}
