//! The one window: sidebar, Today, Inbox, the open email, and the palette.

use std::collections::{HashMap, HashSet};
use std::sync::Arc;

use gpui_kit::component::input::{Input, InputEvent, InputState};
use gpui_kit::prelude::FluentBuilder;
use gpui_kit::*;
use scritto_core::{Body, Email, EmailId, InboxRow, PaletteHit, Store};

use crate::theme as t;
use crate::{Dismiss, GoInbox, GoToday, TogglePalette};

#[derive(Clone, Copy, PartialEq, Eq)]
enum Page {
    Today,
    Inbox,
}

#[allow(dead_code)] // `Failed` is only built with the `html` feature.
enum HtmlBody {
    Rendering,
    Ready { image: Arc<RenderImage>, height: f32 },
    Failed,
}

struct Palette {
    input: Entity<InputState>,
    selected: usize,
    _sub: Subscription,
}

pub struct ScrittoApp {
    store: Store,
    page: Page,
    /// The email shown on top of the current page, if any.
    open: Option<EmailId>,
    palette: Option<Palette>,
    html: HashMap<EmailId, HtmlBody>,
    /// Bundles expanded in the inbox list.
    expanded: HashSet<&'static str>,
    focus: FocusHandle,
}

impl ScrittoApp {
    pub fn new(window: &mut Window, cx: &mut Context<Self>) -> Self {
        let focus = cx.focus_handle();
        focus.focus(window, cx);
        Self {
            store: Store::demo(),
            page: Page::Today,
            open: None,
            palette: None,
            html: HashMap::new(),
            expanded: HashSet::new(),
            focus,
        }
    }

    // ---- commands -------------------------------------------------------

    fn go(&mut self, page: Page, cx: &mut Context<Self>) {
        self.page = page;
        self.open = None;
        cx.notify();
    }

    fn open_email(&mut self, id: EmailId, window: &mut Window, cx: &mut Context<Self>) {
        self.store.mark_read(id);
        self.open = Some(id);
        self.render_html_if_needed(id, window, cx);
        cx.notify();
    }

    #[cfg(feature = "html")]
    fn render_html_if_needed(&mut self, id: EmailId, window: &mut Window, cx: &mut Context<Self>) {
        let Some(Body::Html { html, .. }) = self.store.email(id).map(|e| e.body.clone()) else {
            return;
        };
        if self.html.contains_key(&id) {
            return;
        }
        self.html.insert(id, HtmlBody::Rendering);
        let scale = window.scale_factor();
        let job = cx.background_spawn(async move { crate::html::render(&html, scale) });
        cx.spawn(async move |this, cx| {
            let rendered = job.await;
            let height = rendered.height as f32 / rendered.scale;
            let state = match rendered.into_image() {
                Some(image) => HtmlBody::Ready { image, height },
                None => HtmlBody::Failed,
            };
            this.update(cx, |this, cx| {
                this.html.insert(id, state);
                cx.notify();
            })
            .ok();
        })
        .detach();
    }

    #[cfg(not(feature = "html"))]
    fn render_html_if_needed(&mut self, _: EmailId, _: &mut Window, _: &mut Context<Self>) {}

    fn toggle_palette(&mut self, _: &TogglePalette, window: &mut Window, cx: &mut Context<Self>) {
        if self.palette.take().is_some() {
            self.focus.focus(window, cx);
        } else {
            let input = cx.new(|cx| InputState::new(window, cx).placeholder("Search mail or type a command"));
            let sub = cx.subscribe_in(&input, window, |this, _, ev: &InputEvent, window, cx| match ev {
                InputEvent::Change => {
                    if let Some(p) = this.palette.as_mut() {
                        p.selected = 0;
                    }
                    cx.notify();
                }
                InputEvent::PressEnter { .. } => this.choose_selected(window, cx),
                _ => {}
            });
            input.update(cx, |i, cx| i.focus(window, cx));
            self.palette = Some(Palette { input, selected: 0, _sub: sub });
        }
        cx.notify();
    }

    fn palette_hits(&self, cx: &App) -> Vec<PaletteHit> {
        let query = self.palette.as_ref().map(|p| p.input.read(cx).value()).unwrap_or_default();
        self.store.palette(&query)
    }

    fn choose(&mut self, hit: PaletteHit, window: &mut Window, cx: &mut Context<Self>) {
        self.palette = None;
        self.focus.focus(window, cx);
        match hit {
            PaletteHit::GoToday => self.go(Page::Today, cx),
            PaletteHit::GoInbox => self.go(Page::Inbox, cx),
            PaletteHit::OpenEmail { id, .. } => self.open_email(id, window, cx),
        }
    }

    fn choose_selected(&mut self, window: &mut Window, cx: &mut Context<Self>) {
        let hits = self.palette_hits(cx);
        let i = self.palette.as_ref().map_or(0, |p| p.selected);
        if let Some(hit) = hits.get(i).cloned() {
            self.choose(hit, window, cx);
        }
    }

    fn dismiss(&mut self, _: &Dismiss, window: &mut Window, cx: &mut Context<Self>) {
        if self.palette.take().is_some() {
            self.focus.focus(window, cx);
        } else {
            self.open = None;
        }
        cx.notify();
    }
}

// ---- rendering ----------------------------------------------------------

impl Render for ScrittoApp {
    fn render(&mut self, window: &mut Window, cx: &mut Context<Self>) -> impl IntoElement {
        let main: AnyElement = match (self.open.and_then(|id| self.store.email(id).cloned()), self.page) {
            (Some(email), _) => self.render_email(&email, cx).into_any_element(),
            (None, Page::Today) => self.render_today(cx).into_any_element(),
            (None, Page::Inbox) => self.render_inbox(cx).into_any_element(),
        };

        div()
            .id("root")
            .key_context("Scritto")
            .track_focus(&self.focus)
            .on_action(cx.listener(Self::toggle_palette))
            .on_action(cx.listener(Self::dismiss))
            .on_action(cx.listener(|this, _: &GoToday, _, cx| this.go(Page::Today, cx)))
            .on_action(cx.listener(|this, _: &GoInbox, _, cx| this.go(Page::Inbox, cx)))
            .size_full()
            .relative()
            .flex()
            .bg(t::panel())
            .text_color(t::ink())
            .text_size(px(13.5))
            .child(self.render_sidebar(cx))
            .child(div().flex_1().min_w_0().h_full().flex().flex_col().child(main))
            .when_some(self.palette.as_ref(), |root, _| root.child(self.render_palette(window, cx)))
    }
}

impl ScrittoApp {
    fn render_sidebar(&self, cx: &mut Context<Self>) -> impl IntoElement {
        let today = self.store.today();
        let nav = |id: &'static str, label: &'static str, count: usize, page: Page| {
            let on = self.page == page;
            div()
                .id(id)
                .flex()
                .items_center()
                .h(px(32.))
                .px(px(10.))
                .rounded(px(8.))
                .cursor_pointer()
                .hover(|s| s.bg(t::hover()))
                .when(on, |d| d.bg(t::active()).font_weight(FontWeight::SEMIBOLD))
                .child(label)
                .child(div().ml_auto().text_size(px(12.)).text_color(t::faint()).child(count.to_string()))
                .on_click(cx.listener(move |this, _, _, cx| this.go(page, cx)))
        };

        div()
            .w(px(236.))
            .h_full()
            .flex()
            .flex_col()
            .gap(px(1.))
            .p(px(10.))
            .pt(px(14.))
            .bg(t::sidebar())
            .border_r_1()
            .border_color(t::line())
            .child(
                div()
                    .id("search")
                    .flex()
                    .items_center()
                    .gap(px(8.))
                    .h(px(34.))
                    .px(px(10.))
                    .mb(px(10.))
                    .rounded(px(9.))
                    .bg(t::card())
                    .border_1()
                    .border_color(t::line())
                    .text_color(t::mute())
                    .cursor_pointer()
                    .child("Search")
                    .child(kbd(if cfg!(target_os = "macos") { "⌘K" } else { "Ctrl K" }).ml_auto())
                    .on_click(cx.listener(|this, _, window, cx| this.toggle_palette(&TogglePalette, window, cx))),
            )
            .child(nav("nav-today", "Today", today.needs_you_count(), Page::Today))
            .child(nav("nav-inbox", "Inbox", self.store.unread_count(), Page::Inbox))
            .child(
                div()
                    .mt_auto()
                    .p(px(10.))
                    .flex()
                    .items_center()
                    .gap(px(8.))
                    .text_size(px(12.))
                    .text_color(t::mute())
                    .child(div().flex_none().size(px(8.)).rounded_full().bg(t::ok()))
                    .child("Mail stored on this computer"),
            )
    }

    fn header(&self, title: &str) -> Div {
        div()
            .h(px(50.))
            .flex_none()
            .flex()
            .items_center()
            .gap(px(8.))
            .px(px(16.))
            .bg(t::card())
            .border_b_1()
            .border_color(t::line())
            .child(div().text_size(px(16.)).font_weight(FontWeight::SEMIBOLD).child(title.to_string()))
    }

    // ---- Today --------------------------------------------------------------

    fn render_today(&self, cx: &mut Context<Self>) -> impl IntoElement {
        let v = self.store.today();
        let n = v.needs_you_count();

        let mut needs = card();
        let mut first = true;
        let mut group = |card: Div, label: &str, count: usize| {
            let d = card.child(section_label(label, count, first));
            first = false;
            d
        };

        if !v.reply.is_empty() {
            needs = group(needs, "Reply", v.reply.len());
            for e in &v.reply {
                needs = needs.child(self.email_item(e, "today-reply", cx));
            }
        }
        if !v.todos_due.is_empty() {
            needs = group(needs, "To-dos due", v.todos_due.iter().filter(|t| !t.done).count());
            for todo in &v.todos_due {
                let id = todo.id;
                let linked = todo.email;
                needs = needs.child(
                    item(("todo", id as usize))
                        .child(
                            div()
                                .id(("todo-check", id as usize))
                                .size(px(18.))
                                .rounded_full()
                                .border_1()
                                .border_color(t::ok())
                                .cursor_pointer()
                                .flex()
                                .items_center()
                                .justify_center()
                                .text_color(t::card())
                                .text_size(px(11.))
                                .when(todo.done, |d| d.bg(t::ok()).child("✓"))
                                .on_click(cx.listener(move |this, _, _, cx| {
                                    this.store.toggle_todo(id);
                                    cx.notify();
                                })),
                        )
                        .child(
                            div()
                                .flex_1()
                                .min_w_0()
                                .when(todo.done, |d| d.line_through().text_color(t::faint()))
                                .child(todo.title),
                        )
                        .child(meta(format!("Due {}", todo.due)))
                        .when_some(linked, |d, email| {
                            d.child(chip(("todo-mail", id as usize), "Email", cx.listener(move |this, _, w, cx| {
                                this.open_email(email, w, cx)
                            })))
                        }),
                );
            }
        }
        if !v.reminders.is_empty() {
            needs = group(needs, "Reminders", v.reminders.len());
            for (i, r) in v.reminders.iter().enumerate() {
                let linked = r.email;
                needs = needs.child(
                    item(("reminder", i))
                        .child(kind_icon("⏰", t::warn_soft(), t::warn()))
                        .child(div().flex_1().min_w_0().child(r.title))
                        .child(meta(r.at.to_string()))
                        .when_some(linked, |d, email| {
                            d.child(chip(("rem-mail", i), "Email", cx.listener(move |this, _, w, cx| {
                                this.open_email(email, w, cx)
                            })))
                        }),
                );
            }
        }
        if !v.new_to_read.is_empty() {
            needs = group(needs, "New to read", v.new_to_read.len());
            for e in &v.new_to_read {
                needs = needs.child(self.email_item(e, "today-new", cx));
            }
        }
        if !v.new_senders.is_empty() {
            needs = group(needs, "New senders", v.new_senders.len());
            for (i, s) in v.new_senders.iter().enumerate() {
                needs = needs.child(
                    item(("sender", i))
                        .child(avatar(s.name, 28.))
                        .child(
                            div()
                                .flex_1()
                                .min_w_0()
                                .child(div().font_weight(FontWeight::SEMIBOLD).child(s.name))
                                .child(meta(format!("{} · {}", s.addr, s.subject))),
                        )
                        .child(button(("allow", i), "Allow"))
                        .child(button(("block", i), "Block")),
                );
            }
        }

        let mut coming = card();
        for (i, ev) in v.coming_up.iter().enumerate() {
            coming = coming.child(
                item(("event", i))
                    .child(div().w(px(46.)).text_color(t::mute()).child(ev.time))
                    .child(div().w(px(3.)).h(px(28.)).rounded(px(3.)).bg(t::accent()))
                    .child(
                        div()
                            .flex_1()
                            .min_w_0()
                            .child(div().font_weight(FontWeight::MEDIUM).child(ev.title))
                            .child(meta(ev.detail.to_string())),
                    ),
            );
        }

        let bundles = div().flex().flex_wrap().gap(px(12.)).children(v.bundles.iter().enumerate().map(|(i, b)| {
            let name = b.name;
            div()
                .id(("bundle", i))
                .flex()
                .items_center()
                .gap(px(12.))
                .w(px(250.))
                .p(px(12.))
                .bg(t::card())
                .border_1()
                .border_color(t::line())
                .rounded(px(14.))
                .shadow_sm()
                .cursor_pointer()
                .hover(|s| s.bg(t::hover()))
                .child(kind_icon("▤", t::accent_soft(), t::accent_text()))
                .child(
                    div()
                        .flex_1()
                        .min_w_0()
                        .child(div().font_weight(FontWeight::SEMIBOLD).child(format!("{} · {}", b.name, b.count)))
                        .child(meta(format!("{} unread · {}", b.unread, b.latest)).truncate()),
                )
                .on_click(cx.listener(move |this, _, _, cx| {
                    this.expanded.insert(name);
                    this.go(Page::Inbox, cx)
                }))
        }));

        div()
            .flex_1()
            .flex()
            .flex_col()
            .min_h_0()
            .child(self.header("Today"))
            .child(
                div().id("today-scroll").flex_1().overflow_y_scroll().child(
                    div()
                        .max_w(px(760.))
                        .w_full()
                        .mx_auto()
                        .px(px(28.))
                        .py(px(26.))
                        .flex()
                        .flex_col()
                        .gap(px(10.))
                        .child(
                            div()
                                .mb(px(14.))
                                .child(
                                    div()
                                        .text_size(px(30.))
                                        .font_weight(FontWeight::SEMIBOLD)
                                        .child("Good morning, Lorenzo"),
                                )
                                .child(div().text_size(px(15.)).text_color(t::mute()).child(format!(
                                    "{n} things need you. Everything else can wait."
                                ))),
                        )
                        .child(label("Needs you"))
                        .child(needs)
                        .child(label("Coming up").mt(px(14.)))
                        .child(coming)
                        .child(label("Bundles").mt(px(14.)))
                        .child(bundles),
                ),
            )
    }

    fn email_item(&self, e: &Email, scope: &'static str, cx: &mut Context<Self>) -> Stateful<Div> {
        let id = e.id;
        item((scope, id as usize))
            .cursor_pointer()
            .child(avatar(e.from_name, 28.))
            .child(
                div()
                    .flex_1()
                    .min_w_0()
                    .child(
                        div()
                            .flex()
                            .gap(px(8.))
                            .child(div().font_weight(FontWeight::SEMIBOLD).child(e.from_name))
                            .child(meta(e.when.to_string()).ml_auto()),
                    )
                    .child(div().truncate().child(e.subject))
                    .child(meta(e.snippet.to_string()).truncate()),
            )
            .on_click(cx.listener(move |this, _, w, cx| this.open_email(id, w, cx)))
    }

    // ---- Inbox --------------------------------------------------------------

    fn render_inbox(&self, cx: &mut Context<Self>) -> impl IntoElement {
        let mut list = div().max_w(px(900.)).w_full().mx_auto().bg(t::card()).pb(px(20.));
        for (section, rows) in self.store.inbox() {
            list = list.child(
                div()
                    .px(px(16.))
                    .pt(px(12.))
                    .pb(px(4.))
                    .text_size(px(12.))
                    .font_weight(FontWeight::SEMIBOLD)
                    .text_color(t::faint())
                    .child(section.label()),
            );
            for row in rows {
                match row {
                    InboxRow::Email(e) => list = list.child(self.inbox_row(&e, cx)),
                    InboxRow::Bundle(b) => {
                        let name = b.name;
                        let open = self.expanded.contains(name);
                        list = list.child(
                            div()
                                .id(SharedString::from(format!("inbox-bundle-{name}")))
                                .flex()
                                .items_center()
                                .gap(px(10.))
                                .px(px(16.))
                                .py(px(7.))
                                .cursor_pointer()
                                .hover(|s| s.bg(t::hover()))
                                .child(kind_icon("▤", t::accent_soft(), t::accent_text()))
                                .child(
                                    div()
                                        .flex_1()
                                        .min_w_0()
                                        .child(
                                            div()
                                                .font_weight(FontWeight::MEDIUM)
                                                .child(format!("{} · {} ({} unread)", name, b.count, b.unread)),
                                        )
                                        .child(meta(b.latest.clone()).truncate()),
                                )
                                .child(meta(if open { "▾".into() } else { "▸".into() }))
                                .on_click(cx.listener(move |this, _, _, cx| {
                                    if !this.expanded.remove(name) {
                                        this.expanded.insert(name);
                                    }
                                    cx.notify();
                                })),
                        );
                        if open {
                            for e in self.store.bundle_emails(name) {
                                list = list.child(self.inbox_row(&e, cx).pl(px(40.)));
                            }
                        }
                    }
                }
            }
        }

        div()
            .flex_1()
            .flex()
            .flex_col()
            .min_h_0()
            .child(self.header("Inbox"))
            .child(div().id("inbox-scroll").flex_1().overflow_y_scroll().bg(t::card()).child(list))
    }

    fn inbox_row(&self, e: &Email, cx: &mut Context<Self>) -> Stateful<Div> {
        let id = e.id;
        let weight = if e.unread { FontWeight::BOLD } else { FontWeight::NORMAL };
        div()
            .id(("inbox", id as usize))
            .relative()
            .flex()
            .gap(px(10.))
            .px(px(16.))
            .py(px(7.))
            .cursor_pointer()
            .hover(|s| s.bg(t::hover()))
            .when(e.unread, |d| {
                d.child(div().absolute().left(px(5.)).top(px(20.)).size(px(6.)).rounded_full().bg(t::accent()))
            })
            .child(avatar(e.from_name, 28.))
            .child(
                div()
                    .flex_1()
                    .min_w_0()
                    .child(
                        div()
                            .flex()
                            .gap(px(6.))
                            .child(div().font_weight(weight).truncate().child(e.from_name))
                            .child(meta(e.when.to_string()).ml_auto()),
                    )
                    .child(div().font_weight(weight).truncate().child(e.subject))
                    .child(meta(e.snippet.to_string()).truncate()),
            )
            .on_click(cx.listener(move |this, _, w, cx| this.open_email(id, w, cx)))
    }

    // ---- Open email -----------------------------------------------------------

    fn render_email(&self, e: &Email, cx: &mut Context<Self>) -> impl IntoElement {
        let body: AnyElement = match &e.body {
            Body::Text(text) => plain_body(text).into_any_element(),
            Body::Html { text, .. } => match self.html.get(&e.id) {
                Some(HtmlBody::Ready { image, height }) => div()
                    .child(meta("Rendered with Blitz".into()).mb(px(8.)))
                    .child(
                        img(image.clone())
                            .w(px(html_width()))
                            .h(px(*height))
                            .rounded(px(8.))
                            .border_1()
                            .border_color(t::line()),
                    )
                    .into_any_element(),
                Some(HtmlBody::Rendering) => meta("Rendering HTML…".into()).into_any_element(),
                Some(HtmlBody::Failed) | None => plain_body(text).into_any_element(),
            },
        };

        let toolbar = div()
            .h(px(50.))
            .flex_none()
            .flex()
            .items_center()
            .gap(px(6.))
            .px(px(16.))
            .bg(t::card())
            .border_b_1()
            .border_color(t::line())
            .child(
                div()
                    .id("close-email")
                    .flex()
                    .items_center()
                    .gap(px(6.))
                    .h(px(32.))
                    .px(px(10.))
                    .rounded(px(8.))
                    .text_color(t::mute())
                    .font_weight(FontWeight::MEDIUM)
                    .cursor_pointer()
                    .hover(|s| s.bg(t::hover()).text_color(t::ink()))
                    .child("← Close")
                    .on_click(cx.listener(|this, _, _, cx| {
                        this.open = None;
                        cx.notify();
                    })),
            )
            .child(div().flex_1())
            .child(button("later", "Later"))
            .child(button("todo", "Add to-do"))
            .child(button("reply", "Reply"));

        div()
            .flex_1()
            .flex()
            .flex_col()
            .min_h_0()
            .bg(t::card())
            .child(toolbar)
            .child(
                div().id("email-scroll").flex_1().overflow_y_scroll().child(
                    div()
                        .max_w(px(820.))
                        .w_full()
                        .mx_auto()
                        .px(px(28.))
                        .py(px(22.))
                        .flex()
                        .flex_col()
                        .gap(px(14.))
                        .child(div().text_size(px(22.)).font_weight(FontWeight::SEMIBOLD).child(e.subject))
                        .child(
                            div()
                                .flex()
                                .items_center()
                                .gap(px(10.))
                                .child(avatar(e.from_name, 32.))
                                .child(
                                    div()
                                        .child(div().font_weight(FontWeight::SEMIBOLD).child(e.from_name))
                                        .child(meta(format!("{} · to {} · {}", e.from_addr, e.account, e.when))),
                                ),
                        )
                        .child(body),
                ),
            )
    }

    // ---- Palette ------------------------------------------------------------

    fn render_palette(&self, _window: &mut Window, cx: &mut Context<Self>) -> impl IntoElement {
        let palette = self.palette.as_ref().expect("palette open");
        let hits = self.palette_hits(cx);
        let selected = palette.selected.min(hits.len().saturating_sub(1));

        let panel = div()
            .id("palette")
            .w(px(580.))
            .bg(t::card())
            .border_1()
            .border_color(t::line())
            .rounded(px(14.))
            .shadow_lg()
            .overflow_hidden()
            // Swallow clicks so they don't reach the scrim behind.
            .on_mouse_down(MouseButton::Left, |_, _, cx| cx.stop_propagation())
            .child(div().p(px(8.)).border_b_1().border_color(t::line()).child(Input::new(&palette.input)))
            .child(div().py(px(6.)).children(hits.into_iter().enumerate().map(|(i, hit)| {
                let label = hit.label();
                div()
                    .id(("hit", i))
                    .flex()
                    .items_center()
                    .h(px(36.))
                    .px(px(18.))
                    .cursor_pointer()
                    .when(i == selected, |d| d.bg(t::accent_soft()))
                    .hover(|s| s.bg(t::hover()))
                    .child(div().truncate().child(label))
                    .on_click(cx.listener(move |this, _, w, cx| this.choose(hit.clone(), w, cx)))
            })));

        div()
            .id("scrim")
            .absolute()
            .inset_0()
            .bg(t::scrim())
            .flex()
            .flex_col()
            .items_center()
            .pt(px(90.))
            .on_mouse_down(
                MouseButton::Left,
                cx.listener(|this, _, w, cx| this.dismiss(&Dismiss, w, cx)),
            )
            // Arrow keys move the selection; the text field keeps everything else.
            .capture_key_down(cx.listener(|this, ev: &KeyDownEvent, _, cx| {
                let delta: isize = match ev.keystroke.key.as_str() {
                    "down" => 1,
                    "up" => -1,
                    _ => return,
                };
                let len = this.palette_hits(cx).len() as isize;
                if let Some(p) = this.palette.as_mut() {
                    p.selected = (p.selected as isize + delta).clamp(0, (len - 1).max(0)) as usize;
                }
                cx.stop_propagation();
                cx.notify();
            }))
            .child(panel)
    }
}

// ---- small building blocks -------------------------------------------------

fn html_width() -> f32 {
    #[cfg(feature = "html")]
    {
        crate::html::BODY_WIDTH
    }
    #[cfg(not(feature = "html"))]
    {
        0.0
    }
}

fn card() -> Div {
    div()
        .flex()
        .flex_col()
        .bg(t::card())
        .border_1()
        .border_color(t::line())
        .rounded(px(14.))
        .shadow_sm()
        .overflow_hidden()
}

fn label(text: &str) -> Div {
    div()
        .text_size(px(12.5))
        .font_weight(FontWeight::SEMIBOLD)
        .text_color(t::faint())
        .mx(px(4.))
        .child(text.to_string())
}

fn section_label(text: &str, count: usize, first: bool) -> Div {
    div()
        .flex()
        .gap(px(7.))
        .px(px(16.))
        .pt(px(12.))
        .pb(px(4.))
        .text_size(px(12.5))
        .font_weight(FontWeight::SEMIBOLD)
        .text_color(t::mute())
        .when(!first, |d| d.border_t_1().border_color(t::line()))
        .child(text.to_string())
        .child(div().text_color(t::faint()).font_weight(FontWeight::MEDIUM).child(count.to_string()))
}

fn item(id: impl Into<ElementId>) -> Stateful<Div> {
    div()
        .id(id)
        .flex()
        .items_center()
        .gap(px(10.))
        .px(px(16.))
        .py(px(7.))
        .hover(|s| s.bg(t::hover()))
}

fn meta(text: String) -> Div {
    div().text_size(px(12.5)).text_color(t::mute()).child(text)
}

fn avatar(name: &str, size: f32) -> Div {
    div()
        .size(px(size))
        .flex_none()
        .rounded_full()
        .bg(t::avatar(name))
        .flex()
        .items_center()
        .justify_center()
        .text_color(t::card())
        .text_size(px(size * 0.38))
        .font_weight(FontWeight::SEMIBOLD)
        .child(t::initials(name))
}

fn kind_icon(glyph: &'static str, bg: Rgba, fg: Rgba) -> Div {
    div()
        .size(px(28.))
        .flex_none()
        .rounded(px(8.))
        .bg(bg)
        .text_color(fg)
        .flex()
        .items_center()
        .justify_center()
        .child(glyph)
}

fn kbd(text: &'static str) -> Div {
    div()
        .text_size(px(11.))
        .text_color(t::mute())
        .px(px(5.))
        .rounded(px(5.))
        .border_1()
        .border_color(t::line())
        .bg(t::panel())
        .child(text)
}

/// Plain bordered button, as in the prototype (blue is reserved for final confirms).
fn button(id: impl Into<ElementId>, text: &'static str) -> Stateful<Div> {
    div()
        .id(id)
        .flex()
        .items_center()
        .h(px(28.))
        .px(px(10.))
        .rounded(px(8.))
        .bg(t::card())
        .border_1()
        .border_color(t::line())
        .text_size(px(12.5))
        .font_weight(FontWeight::MEDIUM)
        .cursor_pointer()
        .hover(|s| s.bg(t::hover()))
        .child(text)
}

/// A one-click cross-link chip (to-do → email, reminder → email).
fn chip(
    id: impl Into<ElementId>,
    text: &'static str,
    on_click: impl Fn(&ClickEvent, &mut Window, &mut App) + 'static,
) -> Stateful<Div> {
    div()
        .id(id)
        .px(px(8.))
        .py(px(1.))
        .rounded(px(6.))
        .bg(t::accent_soft())
        .text_color(t::accent_text())
        .text_size(px(12.))
        .font_weight(FontWeight::MEDIUM)
        .cursor_pointer()
        .child(text)
        .on_click(on_click)
}

fn plain_body(text: &str) -> Div {
    div()
        .max_w(px(640.))
        .text_size(px(14.))
        .line_height(px(22.))
        .flex()
        .flex_col()
        .gap(px(10.))
        .children(text.split("\n\n").map(|p| div().child(p.to_string())))
}
