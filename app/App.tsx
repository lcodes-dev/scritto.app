// The window: a sidebar with the pages and accounts, the page itself, and an
// open conversation on top; ⌘K opens the command palette. Before a licence
// code is typed in it asks for one, and without any account it shows the
// welcome page.
import { effect, keymap, mount, View } from "nsh";
import { Application, Window } from "nsh/desktop";
import { TitleBar } from "nsh/base";
import { promptForUpdate } from "nsh/updater";
import { CommandPalette } from "./src/CommandPalette";
import { openComposer, undoLastAction, writeEmail, writeEmailFromLink } from "./src/Composer";
import { ConfirmationToast } from "./src/ConfirmationToast";
import { AddAccountPage } from "./src/pages/AddAccountPage";
import { CalendarPage } from "./src/pages/CalendarPage";
import { ClaudeCodeAndCodexPage } from "./src/pages/ClaudeCodeAndCodexPage";
import { ConnectionsPage } from "./src/pages/ConnectionsPage";
import { ConversationPage } from "./src/pages/ConversationPage";
import { InboxPage } from "./src/pages/InboxPage";
import { LicencePage } from "./src/pages/LicencePage";
import { NotesPage } from "./src/pages/NotesPage";
import { RulesPage } from "./src/pages/RulesPage";
import { BlockedSendersPage } from "./src/pages/BlockedSendersPage";
import { SettingsPage } from "./src/pages/SettingsPage";
import { SenderAddressesPage } from "./src/pages/SenderAddressesPage";
import { TodayPage } from "./src/pages/TodayPage";
import { TodoPage } from "./src/pages/TodoPage";
import { Sidebar } from "./src/Sidebar";
import {
  goBack,
  conversation,
  checkForNewMail,
  draftsToShow,
  goToPage,
  hasAccounts,
  keepScreensUpToDate,
  launchArguments,
  licence,
  openCommandPalette,
  page,
  performAndClose,
  showChosenAppIcon,
  showChosenLook,
  showInboxOf,
} from "./src/store";

keymap.bind("mod+1", () => goToPage("today"));
keymap.bind("mod+2", () => showInboxOf(null));
keymap.bind("mod+3", () => goToPage("todo"));
keymap.bind("mod+4", () => goToPage("calendar"));
keymap.bind("mod+5", () => goToPage("notes"));
keymap.bind("mod+6", () => goToPage("later"));
keymap.bind("mod+k", openCommandPalette);
keymap.bind("escape", goBack);
keymap.bind("mod+z", undoLastAction);
keymap.bind("mod+n", () => writeEmail({ type: "new" }));
keymap.bind("shift+mod+n", checkForNewMail);
keymap.bind("c", () => writeEmail({ type: "new" }));
keymap.bind("e", () => {
  const shown = conversation();
  if (shown?.isInInbox) performAndClose({ type: "archiveConversation", conversationId: shown.conversationId });
});
keymap.bind("u", () => {
  const shown = conversation();
  if (shown) performAndClose({ type: "markConversationAsUnread", conversationId: shown.conversationId });
});
keymap.bind("r", () => {
  const shown = conversation();
  if (shown) writeEmail({ type: "reply", messageId: shown.shownMessage.messageId, toEveryone: false });
});
keymap.bind("a", () => {
  const shown = conversation();
  if (shown) writeEmail({ type: "reply", messageId: shown.shownMessage.messageId, toEveryone: true });
});
keymap.bind("f", () => {
  const shown = conversation();
  if (shown) writeEmail({ type: "forward", messageId: shown.shownMessage.messageId });
});

// As the system's mail app, Linux starts Scritto with a mailto: link; a later
// launch hands its link to the Scritto already running.
launchArguments().forEach(writeEmailFromLink);
Application.on("secondInstance", ({ args }) => args.forEach(writeEmailFromLink));

effect(showChosenLook);
showChosenAppIcon();

// An email an AI app wrote opens for the person to check and send.
effect(() => draftsToShow().forEach((draftId) => openComposer(draftId)));

keepScreensUpToDate();
// Asks only when there is a new version, as Mac apps do; development runs never update.
promptForUpdate({ quiet: true });

function CurrentPage() {
  return (
    <>
      <If when={page() === "today"}>
        <TodayPage />
      </If>
      <If when={page() === "inbox" || page() === "later" || page() === "archivedAccount"}>
        <InboxPage />
      </If>
      <If when={page() === "todo"}>
        <TodoPage />
      </If>
      <If when={page() === "calendar"}>
        <CalendarPage />
      </If>
      <If when={page() === "notes"}>
        <NotesPage />
      </If>
      <If when={page() === "connections"}>
        <ConnectionsPage />
      </If>
      <If when={page() === "addAccount"}>
        <AddAccountPage isWelcome={false} />
      </If>
      <If when={page() === "rules"}>
        <RulesPage />
      </If>
      <If when={page() === "senderAddresses"}>
        <SenderAddressesPage />
      </If>
      <If when={page() === "claudeCodeAndCodex"}>
        <ClaudeCodeAndCodexPage />
      </If>
      <If when={page() === "blockedSenders"}>
        <BlockedSendersPage />
      </If>
      <If when={page() === "settings"}>
        <SettingsPage />
      </If>
      <If when={page() === "licence"}>
        <LicencePage />
      </If>
    </>
  );
}

/** The window's top bar, in the theme's colours: the sidebar's over the
 * sidebar (with the window's buttons), the page header's over the page. */
function AppTitleBar() {
  const showsSidebar = () => licence().isLicensed && hasAccounts();
  return (
    <TitleBar class={showsSidebar() ? "bg-sidebar max-[640px]:bg-card" : "bg-background"}>
      <If when={showsSidebar()}>
        <View class="absolute bottom-0 left-[236px] right-0 top-0 border-l border-sidebar-border bg-card max-[640px]:left-0 max-[640px]:border-l-0" />
      </If>
    </TitleBar>
  );
}

function App() {
  return (
    <View class="flex-1">
      <AppTitleBar />
      <AppContent />
    </View>
  );
}

function AppContent() {
  return (
    <If
      when={licence().isLicensed}
      else={
        <View class="flex-1 bg-background">
          <LicencePage />
        </View>
      }
    >
      <MailApp />
    </If>
  );
}

function MailApp() {
  return (
    <If when={hasAccounts()} else={<View class="flex-1 bg-background"><AddAccountPage isWelcome /></View>}>
      <View class="flex-1 flex-row bg-background">
        <Sidebar />
        <View class="flex-1">
          <CurrentPage />
          <If when={conversation()}>{(shown) => <ConversationPage conversation={shown()} />}</If>
          <ConfirmationToast />
          <CommandPalette />
        </View>
      </View>
    </If>
  );
}

mount(() => (
  <Window id="main" title="Scritto" titleBar={{ style: "hidden" }} defaultSize={{ width: 1100, height: 760 }} minSize={{ width: 480, height: 480 }}>
    <App />
  </Window>
));
