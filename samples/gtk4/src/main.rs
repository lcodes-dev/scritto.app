//! Scritto GTK4 + libadwaita sample (Linux front end).
//!
//! Same screens as the SwiftUI sample, backed by the same `scritto_core`
//! crate: Today column, Inbox list, an email that opens on top of the list
//! (Close or Esc goes back), HTML body in WebKitGTK 6, and "Mark replied".
//!
//! For scripted screenshots a few env vars pick the starting state:
//! SCRITTO_PAGE=inbox, SCRITTO_OPEN=<message id>, SCRITTO_DARK=1.

use adw::prelude::*;
use gtk::{gdk, gio, glib};
use scritto_core::{
    Action, BundleCard, Core, Listener, MessageSummary, RowKind, SenderDecision, Topic, TodayRow,
};
use std::{cell::RefCell, rc::Rc, sync::Arc};
use webkit6::prelude::*;

const APP_ID: &str = "app.scritto.GtkSample";
const COLUMN: i32 = 760;

#[derive(Clone, Copy, PartialEq)]
enum Page {
    Today,
    Inbox,
}

impl Page {
    fn name(self) -> &'static str {
        match self {
            Page::Today => "today",
            Page::Inbox => "inbox",
        }
    }
    fn title(self) -> &'static str {
        match self {
            Page::Today => "Today",
            Page::Inbox => "Inbox",
        }
    }
}

struct MessageWidgets {
    back: gtk::Button,
    back_label: adw::ButtonContent,
    subject: gtk::Label,
    avatar: adw::Avatar,
    from: gtk::Label,
    to: gtk::Label,
    date: gtk::Label,
    chip: gtk::Label,
    web: webkit6::WebView,
}

struct Ui {
    core: Arc<Core>,
    page: RefCell<Page>,
    opened: RefCell<Option<String>>,
    query: RefCell<String>,
    stack: gtk::Stack,
    sidebar: gtk::ListBox,
    unread_badge: gtk::Label,
    today_box: gtk::Box,
    inbox_box: gtk::Box,
    msg: MessageWidgets,
}

fn main() -> glib::ExitCode {
    let app = adw::Application::builder()
        .application_id(APP_ID)
        .flags(gio::ApplicationFlags::NON_UNIQUE)
        .build();
    app.connect_startup(|_| {
        let css = gtk::CssProvider::new();
        css.load_from_string(include_str!("style.css"));
        gtk::style_context_add_provider_for_display(
            &gdk::Display::default().expect("no display"),
            &css,
            gtk::STYLE_PROVIDER_PRIORITY_APPLICATION,
        );
        if std::env::var_os("SCRITTO_DARK").is_some() {
            adw::StyleManager::default().set_color_scheme(adw::ColorScheme::ForceDark);
        }
    });
    app.connect_activate(build_window);
    app.run_with_args::<&str>(&[])
}

fn build_window(app: &adw::Application) {
    let core = Core::demo();

    // ----- sidebar -------------------------------------------------------
    let sidebar = gtk::ListBox::new();
    sidebar.add_css_class("navigation-sidebar");
    let unread_badge = gtk::Label::new(None);
    unread_badge.add_css_class("dim-label");
    sidebar.append(&sidebar_row("weather-clear-symbolic", "Today", None));
    sidebar.append(&sidebar_row("mail-unread-symbolic", "Inbox", Some(&unread_badge)));

    let version = gtk::Label::new(Some(&core.version()));
    version.add_css_class("version");
    version.set_xalign(0.0);
    let side_body = gtk::Box::new(gtk::Orientation::Vertical, 0);
    side_body.append(&sidebar);
    let filler = gtk::Box::new(gtk::Orientation::Vertical, 0);
    filler.set_vexpand(true);
    side_body.append(&filler);
    side_body.append(&version);
    let side_tv = adw::ToolbarView::new();
    side_tv.add_top_bar(&adw::HeaderBar::builder().title_widget(&adw::WindowTitle::new("Scritto", "")).build());
    side_tv.set_content(Some(&side_body));
    let side_page = adw::NavigationPage::new(&side_tv, "Scritto");

    // ----- Today ---------------------------------------------------------
    let today_box = gtk::Box::new(gtk::Orientation::Vertical, 0);
    let today_tv = page_shell("Today", &today_box, None);

    // ----- Inbox ---------------------------------------------------------
    let inbox_box = gtk::Box::new(gtk::Orientation::Vertical, 0);
    let search = gtk::SearchEntry::builder()
        .placeholder_text("Search people, subjects")
        .width_request(320)
        .build();
    let inbox_tv = page_shell("Inbox", &inbox_box, Some(&search));

    // ----- Message (opens on top) ---------------------------------------
    let (msg_tv, msg, mark_btn) = message_page();

    let stack = gtk::Stack::builder()
        .transition_duration(220)
        .hhomogeneous(false)
        .vhomogeneous(false)
        .build();
    stack.add_named(&today_tv, Some("today"));
    stack.add_named(&inbox_tv, Some("inbox"));
    stack.add_named(&msg_tv, Some("message"));
    let content_page = adw::NavigationPage::new(&stack, "Today");

    let split = adw::NavigationSplitView::builder()
        .sidebar(&side_page)
        .content(&content_page)
        .min_sidebar_width(180.0)
        .max_sidebar_width(220.0)
        .build();

    let window = adw::ApplicationWindow::builder()
        .application(app)
        .title("Scritto")
        .default_width(1200)
        .default_height(800)
        .content(&split)
        .build();

    // Collapse the sidebar when tiled into a narrow column (Hyprland halves).
    let bp = adw::Breakpoint::new(adw::BreakpointCondition::new_length(
        adw::BreakpointConditionLengthType::MaxWidth,
        640.0,
        adw::LengthUnit::Sp,
    ));
    bp.add_setter(&split, "collapsed", Some(&true.to_value()));
    window.add_breakpoint(bp);

    let ui = Rc::new(Ui {
        core,
        page: RefCell::new(Page::Today),
        opened: RefCell::new(None),
        query: RefCell::new(String::new()),
        stack,
        sidebar,
        unread_badge,
        today_box,
        inbox_box,
        msg,
    });

    // ----- wiring --------------------------------------------------------
    {
        let ui2 = ui.clone();
        let split = split.clone();
        let content_page = content_page.clone();
        ui.sidebar.connect_row_selected(move |_, row| {
            let Some(row) = row else { return };
            let page = if row.index() == 0 { Page::Today } else { Page::Inbox };
            content_page.set_title(page.title());
            ui2.show_page(page);
            split.set_show_content(true);
        });
    }
    {
        let ui2 = ui.clone();
        search.connect_search_changed(move |e| {
            *ui2.query.borrow_mut() = e.text().to_string();
            ui2.reload(&[Topic::Inbox]);
        });
    }
    {
        let ui2 = ui.clone();
        ui.msg.back.connect_clicked(move |_| ui2.close());
    }
    {
        let ui2 = ui.clone();
        mark_btn.connect_clicked(move |_| ui2.mark_replied());
    }

    // Keyboard: Esc closes the email, Ctrl+1/2 switch pages, Ctrl+R marks replied,
    // Ctrl+F focuses search.
    let keys = gtk::ShortcutController::new();
    keys.set_scope(gtk::ShortcutScope::Global);
    // Capture phase so the WebView (which handles Ctrl+R itself) does not eat it.
    keys.set_propagation_phase(gtk::PropagationPhase::Capture);
    let add = |trigger: &str, f: Box<dyn Fn() -> bool>| {
        keys.add_shortcut(gtk::Shortcut::new(
            gtk::ShortcutTrigger::parse_string(trigger),
            Some(gtk::CallbackAction::new(move |_, _| f().into())),
        ));
    };
    let u = ui.clone();
    add("Escape", Box::new(move || u.opened.borrow().is_some() && { u.close(); true }));
    let u = ui.clone();
    add("<Control>1", Box::new(move || { u.select(Page::Today); true }));
    let u = ui.clone();
    add("<Control>2", Box::new(move || { u.select(Page::Inbox); true }));
    let u = ui.clone();
    add("<Control>r", Box::new(move || u.opened.borrow().is_some() && { u.mark_replied(); true }));
    let (u, s) = (ui.clone(), search.clone());
    add("<Control>f", Box::new(move || { u.select(Page::Inbox); s.grab_focus(); true }));
    window.add_controller(keys);
    if std::env::var_os("SCRITTO_DEBUG_FOCUS").is_some() {
        window.connect_focus_widget_notify(|w| eprintln!("focus -> {:?}", GtkWindowExt::focus(w).map(|f| f.type_())));
        let dbg = gtk::EventControllerKey::new();
        dbg.set_propagation_phase(gtk::PropagationPhase::Capture);
        dbg.connect_key_pressed(|_, k, _, m| { eprintln!("key {:?} {:?}", k.name(), m); glib::Propagation::Proceed });
        window.add_controller(dbg);
    }

    // The core says which screens changed (from any thread); re-read them on
    // the GTK main loop. This is the whole Linux side of the change plumbing.
    let (tx, rx) = async_channel::unbounded();
    ui.core.subscribe(Arc::new(ChannelListener(tx)));
    let weak = Rc::downgrade(&ui);
    glib::spawn_future_local(async move {
        while let Ok(topics) = rx.recv().await {
            let Some(ui) = weak.upgrade() else { break };
            ui.reload(&topics);
        }
    });

    ui.reload(&[Topic::Today, Topic::Inbox]);
    let start = match std::env::var("SCRITTO_PAGE").as_deref() {
        Ok("inbox") => Page::Inbox,
        _ => Page::Today,
    };
    ui.select(start);
    window.present();
    if let Ok(id) = std::env::var("SCRITTO_OPEN") {
        glib::timeout_add_local_once(std::time::Duration::from_millis(500), move || ui.open(&id));
    }
}

impl Ui {
    fn select(&self, page: Page) {
        let idx = if page == Page::Today { 0 } else { 1 };
        self.sidebar.select_row(self.sidebar.row_at_index(idx).as_ref());
        self.show_page(page);
        self.focus_first_row();
    }

    /// Keyboard users land on the first row of the page, so Up/Down + Enter
    /// work straight after Ctrl+1 / Ctrl+2 or after closing an email.
    fn focus_first_row(&self) {
        let page_box = if *self.page.borrow() == Page::Today { &self.today_box } else { &self.inbox_box };
        let mut child = page_box.first_child();
        while let Some(c) = child {
            if let Some(list) = c.downcast_ref::<gtk::ListBox>() {
                let mut i = 0;
                while let Some(row) = list.row_at_index(i) {
                    if row.is_activatable() {
                        row.grab_focus();
                        return;
                    }
                    i += 1;
                }
            }
            child = c.next_sibling();
        }
    }

    fn show_page(&self, page: Page) {
        *self.page.borrow_mut() = page;
        *self.opened.borrow_mut() = None;
        self.stack.set_transition_type(gtk::StackTransitionType::Crossfade);
        self.stack.set_visible_child_name(page.name());
    }

    fn open(self: &Rc<Self>, id: &str) {
        let Ok(d) = self.core.message(id.to_string()) else { return };
        let s = &d.summary;
        let m = &self.msg;
        m.back_label.set_label(self.page.borrow().title());
        m.subject.set_label(&s.subject);
        m.avatar.set_text(Some(&s.from_name));
        m.from.set_markup(&format!(
            "<b>{}</b>  <span alpha=\"60%\">{}</span>",
            glib::markup_escape_text(&s.from_name),
            glib::markup_escape_text(&s.from_address)
        ));
        m.to.set_label(&format!("to {}", d.to.join(", ")));
        m.date.set_label(&d.date_label);
        m.chip.set_visible(s.linked_todo.is_some());
        m.chip.set_label(&format!("✓ {}", s.linked_todo.clone().unwrap_or_default()));
        m.web.load_html(&wrap_html(&d.html_body), None);
        *self.opened.borrow_mut() = Some(s.id.clone());
        self.stack.set_transition_type(gtk::StackTransitionType::OverUp);
        self.stack.set_visible_child_name("message");
        self.send(Action::OpenMessage { id: id.to_string() });
    }

    fn close(&self) {
        *self.opened.borrow_mut() = None;
        self.stack.set_transition_type(gtk::StackTransitionType::UnderDown);
        self.stack.set_visible_child_name(self.page.borrow().name());
        self.focus_first_row();
    }

    fn mark_replied(self: &Rc<Self>) {
        let id = self.opened.borrow().clone();
        if let Some(id) = id {
            self.send(Action::MarkReplied { id });
            self.close();
        }
    }

    /// The only write path. Errors would become a toast in the real app.
    fn send(&self, action: Action) {
        let _ = self.core.dispatch(action);
    }

    /// Re-reads the screens the core says changed. Rebuilding is fine for a
    /// sample; the real app would use gio::ListStore + ListView for big inboxes.
    fn reload(self: &Rc<Self>, topics: &[Topic]) {
        if topics.contains(&Topic::Today) {
            self.build_today();
        }
        if topics.contains(&Topic::Inbox) {
            self.build_inbox();
        }
    }

    fn build_today(self: &Rc<Self>) {
        clear(&self.today_box);
        let b = &self.today_box;
        let t = self.core.today();
        b.append(&label(&t.greeting, &["greeting"]));
        let date = glib::DateTime::now_local().unwrap().format("%A %-d %B %Y").unwrap();
        b.append(&label(&date, &["dim-label"]));

        b.append(&label("Needs you", &["page-heading"]));
        if t.needs_you.is_empty() {
            b.append(&label("All clear.", &["dim-label"]));
        }
        for sec in &t.needs_you {
            b.append(&section_label(&sec.title, Some(sec.rows.len())));
            b.append(&self.today_list(&sec.rows));
        }

        b.append(&label("Coming up", &["page-heading"]));
        b.append(&section_label("Today", None));
        b.append(&self.today_list(&t.coming_up));

        b.append(&label("Bundles", &["page-heading"]));
        let flow = gtk::FlowBox::builder()
            .selection_mode(gtk::SelectionMode::None)
            .column_spacing(12)
            .row_spacing(12)
            .min_children_per_line(1)
            .max_children_per_line(3)
            .homogeneous(true)
            .margin_top(10)
            .build();
        for bc in &t.bundles {
            flow.append(&bundle_tile(bc));
        }
        b.append(&flow);
    }

    fn today_list(self: &Rc<Self>, rows: &[TodayRow]) -> gtk::ListBox {
        let list = boxed_list();
        for r in rows {
            list.append(&self.today_row(r));
        }
        let ui = self.clone();
        list.connect_row_activated(move |_, row| {
            let id = row.widget_name();
            if !id.is_empty() && id != "GtkListBoxRow" {
                ui.open(&id);
            }
        });
        list
    }

    fn today_row(self: &Rc<Self>, r: &TodayRow) -> gtk::ListBoxRow {
        let (tone, icon) = kind_style(&r.kind);
        let h = gtk::Box::new(gtk::Orientation::Horizontal, 12);
        h.set_margin_start(14);
        h.set_margin_end(14);
        h.set_margin_top(10);
        h.set_margin_bottom(10);
        let stripe = gtk::Box::new(gtk::Orientation::Vertical, 0);
        stripe.add_css_class("stripe");
        stripe.add_css_class(tone);
        h.append(&stripe);
        let img = gtk::Image::from_icon_name(icon);
        img.add_css_class(tone);
        img.set_valign(gtk::Align::Start);
        img.set_margin_top(2);
        h.append(&img);

        let v = gtk::Box::new(gtk::Orientation::Vertical, 2);
        v.set_hexpand(true);
        v.append(&ellipsized(&r.title, "row-title"));
        v.append(&ellipsized(&r.detail, "row-detail"));
        if r.kind == RowKind::NewSender {
            if let Some(id) = r.message_id.clone() {
                let btns = gtk::Box::new(gtk::Orientation::Horizontal, 6);
                btns.set_margin_top(6);
                for (text, d) in [
                    ("Allow", SenderDecision::Allow),
                    ("Block sender", SenderDecision::BlockSender),
                    ("Block domain", SenderDecision::BlockDomain),
                ] {
                    let btn = gtk::Button::with_label(text);
                    btn.add_css_class("small-button");
                    let (ui, id) = (self.clone(), id.clone());
                    btn.connect_clicked(move |_| {
                        ui.send(Action::DecideSender { message_id: id.clone(), decision: d.clone() });
                    });
                    btns.append(&btn);
                }
                v.append(&btns);
            }
        }
        h.append(&v);
        let time = label(&r.time_label, &["time"]);
        time.set_valign(gtk::Align::Start);
        h.append(&time);

        let row = gtk::ListBoxRow::builder().child(&h).build();
        match (&r.message_id, &r.kind) {
            (Some(id), k) if *k != RowKind::NewSender => row.set_widget_name(id),
            _ => row.set_activatable(false),
        }
        row
    }

    fn build_inbox(self: &Rc<Self>) {
        clear(&self.inbox_box);
        let q = self.query.borrow().clone();
        let inbox = self.core.inbox(q.clone());
        let n = inbox.unread;
        self.unread_badge.set_label(&if n > 0 { n.to_string() } else { String::new() });
        let msgs = inbox.messages;
        self.inbox_box.append(&section_label("Today", Some(msgs.len())));
        if msgs.is_empty() {
            self.inbox_box.append(&label(&format!("No emails match “{q}”."), &["dim-label"]));
            return;
        }
        let list = boxed_list();
        for m in &msgs {
            list.append(&inbox_row(m));
        }
        let ui = self.clone();
        list.connect_row_activated(move |_, row| ui.open(&row.widget_name()));
        self.inbox_box.append(&list);
    }
}

// ---------------------------------------------------------------------------
// Widgets
// ---------------------------------------------------------------------------

/// Forwards change notices from the core to the GTK main loop.
struct ChannelListener(async_channel::Sender<Vec<Topic>>);

impl Listener for ChannelListener {
    fn changed(&self, topics: Vec<Topic>) {
        let _ = self.0.send_blocking(topics);
    }
}

fn page_shell(title: &str, body: &gtk::Box, title_widget: Option<&gtk::SearchEntry>) -> adw::ToolbarView {
    body.set_margin_start(28);
    body.set_margin_end(28);
    body.set_margin_bottom(40);
    let clamp = adw::Clamp::builder().maximum_size(COLUMN).tightening_threshold(COLUMN).child(body).build();
    let scroller = gtk::ScrolledWindow::builder()
        .hscrollbar_policy(gtk::PolicyType::Never)
        .child(&clamp)
        .vexpand(true)
        .build();
    let header = adw::HeaderBar::new();
    match title_widget {
        Some(w) => header.set_title_widget(Some(w)),
        None => header.set_title_widget(Some(&adw::WindowTitle::new(title, ""))),
    }
    let tv = adw::ToolbarView::new();
    tv.add_top_bar(&header);
    tv.set_content(Some(&scroller));
    tv
}

fn message_page() -> (adw::ToolbarView, MessageWidgets, gtk::Button) {
    let back = gtk::Button::new();
    let back_content = adw::ButtonContent::builder().icon_name("go-previous-symbolic").label("Inbox").build();
    back.set_child(Some(&back_content));
    back.add_css_class("flat");
    back.set_tooltip_text(Some("Close (Esc)"));

    let later = gtk::Button::with_label("Later");
    let mark = gtk::Button::with_label("Mark replied");
    mark.set_tooltip_text(Some("Ctrl+R"));
    let header = adw::HeaderBar::builder().show_title(false).build();
    header.pack_start(&back);
    header.pack_end(&mark);
    header.pack_end(&later);

    let subject = label("", &["subject"]);
    subject.set_wrap(true);
    let avatar = adw::Avatar::new(32, None, true);
    let from = gtk::Label::new(None);
    from.set_xalign(0.0);
    let to = label("", &["row-detail"]);
    let date = label("", &["time"]);
    date.set_hexpand(true);
    date.set_halign(gtk::Align::End);
    date.set_valign(gtk::Align::Start);
    let who = gtk::Box::new(gtk::Orientation::Vertical, 1);
    who.append(&from);
    who.append(&to);
    let from_row = gtk::Box::new(gtk::Orientation::Horizontal, 10);
    from_row.append(&avatar);
    from_row.append(&who);
    from_row.append(&date);
    let chip = label("", &["chip"]);
    chip.set_halign(gtk::Align::Start);

    // Email body: JS off, ephemeral session, strict CSP in the wrapper,
    // transparent background so it follows the window in dark mode.
    let settings = webkit6::Settings::new();
    settings.set_enable_javascript(false);
    settings.set_enable_developer_extras(false);
    let session = webkit6::NetworkSession::new_ephemeral();
    let web = webkit6::WebView::builder()
        .network_session(&session)
        .settings(&settings)
        .vexpand(true)
        .build();
    web.set_background_color(&gdk::RGBA::new(0.0, 0.0, 0.0, 0.0));
    web.connect_decide_policy(|_, decision, kind| {
        if kind != webkit6::PolicyDecisionType::NavigationAction {
            return false;
        }
        let Some(nav) = decision.downcast_ref::<webkit6::NavigationPolicyDecision>() else { return false };
        let Some(action) = nav.navigation_action() else { return false };
        if action.navigation_type() != webkit6::NavigationType::LinkClicked {
            return false;
        }
        if let Some(uri) = action.request().and_then(|r| r.uri()) {
            gtk::UriLauncher::new(&uri).launch(None::<&gtk::Window>, None::<&gio::Cancellable>, |_| {});
        }
        decision.ignore();
        true
    });

    let col = gtk::Box::new(gtk::Orientation::Vertical, 10);
    col.set_margin_start(28);
    col.set_margin_end(28);
    col.set_margin_top(20);
    col.append(&subject);
    col.append(&from_row);
    col.append(&chip);
    col.append(&web);
    let clamp = adw::Clamp::builder().maximum_size(COLUMN).tightening_threshold(COLUMN).child(&col).build();

    let tv = adw::ToolbarView::new();
    tv.add_top_bar(&header);
    tv.set_content(Some(&clamp));
    tv.set_top_bar_style(adw::ToolbarStyle::Raised);
    (tv, MessageWidgets { back, back_label: back_content, subject, avatar, from, to, date, chip, web }, mark)
}

fn inbox_row(m: &MessageSummary) -> gtk::ListBoxRow {
    let h = gtk::Box::new(gtk::Orientation::Horizontal, 12);
    h.set_margin_start(14);
    h.set_margin_end(14);
    h.set_margin_top(11);
    h.set_margin_bottom(11);
    if m.unread {
        h.add_css_class("unread");
    }
    let dot = gtk::Box::new(gtk::Orientation::Vertical, 0);
    dot.add_css_class("unread-dot");
    dot.set_valign(gtk::Align::Start);
    h.append(&dot);
    let av = adw::Avatar::new(32, Some(&m.from_name), true);
    av.set_valign(gtk::Align::Start);
    h.append(&av);

    let v = gtk::Box::new(gtk::Orientation::Vertical, 2);
    v.set_hexpand(true);
    let top = gtk::Box::new(gtk::Orientation::Horizontal, 6);
    let from = ellipsized(&m.from_name, "from");
    from.set_hexpand(true);
    top.append(&from);
    if m.has_attachment {
        let clip = gtk::Image::from_icon_name("mail-attachment-symbolic");
        clip.add_css_class("muted");
        top.append(&clip);
    }
    top.append(&label(&m.time_label, &["time"]));
    v.append(&top);
    v.append(&ellipsized(&m.subject, "row-title"));
    v.append(&ellipsized(&m.preview, "row-detail"));
    if let Some(todo) = &m.linked_todo {
        let chip = label(&format!("✓ {todo}"), &["chip"]);
        chip.set_halign(gtk::Align::Start);
        chip.set_margin_top(4);
        v.append(&chip);
    }
    h.append(&v);
    let row = gtk::ListBoxRow::builder().child(&h).build();
    row.set_widget_name(&m.id);
    row
}

fn bundle_tile(b: &BundleCard) -> gtk::Widget {
    let h = gtk::Box::new(gtk::Orientation::Horizontal, 10);
    h.add_css_class("card");
    h.add_css_class("bundle");
    let icon = if b.name == "Newsletters" { "x-office-document-symbolic" } else { "preferences-system-notifications-symbolic" };
    let img = gtk::Image::from_icon_name(icon);
    img.add_css_class("bundle-icon");
    h.append(&img);
    let v = gtk::Box::new(gtk::Orientation::Vertical, 1);
    v.append(&ellipsized(&format!("{} · {}", b.name, b.count), "row-title"));
    v.append(&ellipsized(&b.senders.join(", "), "row-detail"));
    h.append(&v);
    h.upcast()
}

fn sidebar_row(icon: &str, text: &str, badge: Option<&gtk::Label>) -> gtk::ListBoxRow {
    let h = gtk::Box::new(gtk::Orientation::Horizontal, 10);
    h.append(&gtk::Image::from_icon_name(icon));
    let l = gtk::Label::new(Some(text));
    l.set_hexpand(true);
    l.set_xalign(0.0);
    h.append(&l);
    if let Some(b) = badge {
        h.append(b);
    }
    gtk::ListBoxRow::builder().child(&h).build()
}

fn boxed_list() -> gtk::ListBox {
    let list = gtk::ListBox::new();
    list.add_css_class("boxed-list");
    list.set_selection_mode(gtk::SelectionMode::None);
    list
}

fn section_label(text: &str, count: Option<usize>) -> gtk::Label {
    let l = gtk::Label::new(None);
    let c = count.map(|c| format!("  <span weight=\"normal\">{c}</span>")).unwrap_or_default();
    l.set_markup(&format!("{}{c}", glib::markup_escape_text(text)));
    l.add_css_class("section-label");
    l.set_xalign(0.0);
    l
}

fn label(text: &str, classes: &[&str]) -> gtk::Label {
    let l = gtk::Label::new(Some(text));
    l.set_xalign(0.0);
    for c in classes {
        l.add_css_class(c);
    }
    l
}

fn ellipsized(text: &str, class: &str) -> gtk::Label {
    let l = label(text, &[class]);
    l.set_ellipsize(gtk::pango::EllipsizeMode::End);
    l.set_single_line_mode(true);
    l
}

fn clear(b: &gtk::Box) {
    while let Some(c) = b.first_child() {
        b.remove(&c);
    }
}

fn kind_style(k: &RowKind) -> (&'static str, &'static str) {
    match k {
        RowKind::Reply => ("accent", "mail-reply-sender-symbolic"),
        RowKind::Todo => ("ok", "object-select-symbolic"),
        RowKind::Reminder => ("warn", "alarm-symbolic"),
        RowKind::NewToRead => ("accent", "mail-unread-symbolic"),
        RowKind::NewSender => ("accent", "contact-new-symbolic"),
        RowKind::Event => ("muted", "x-office-calendar-symbolic"),
    }
}

/// Same wrapper as the macOS sample: strict CSP (no scripts, no remote
/// loads, so no tracking pixels), and light/dark friendly defaults.
fn wrap_html(body: &str) -> String {
    format!(
        r#"<!doctype html><html><head><meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline'">
<style>
  :root {{ color-scheme: light dark; }}
  body {{ margin: 8px 0 24px; font: 14px/1.6 system-ui, sans-serif; }}
  @media (prefers-color-scheme: dark) {{ [style*="background"] {{ color: #1d1d1f; }} }}
</style></head><body>{body}</body></html>"#
    )
}
