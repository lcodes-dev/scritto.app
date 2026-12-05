mod support;

use std::sync::Arc;

use jiff::ZonedDateTime;
use scritto_core::{CalendarScreen, CalendarView, EventChanges, NewCalendarAccount, NewEvent, Scritto, UserAction};
use support::fake_calendar_server::{FakeCalendarServer, USER_NAME};
use support::fake_mail_server::PASSWORD;

struct Setup {
    _profile: tempfile::TempDir,
    scritto: Arc<Scritto>,
    server: FakeCalendarServer,
    today: jiff::civil::Date,
}

const CALL_PATH: &str = "/calendars/me/work/call.ics";

fn call_with_kiko(day: jiff::civil::Date, title: &str) -> String {
    let day = day.strftime("%Y%m%d");
    format!(
        "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Other app//EN\r\nBEGIN:VEVENT\r\nUID:call-with-kiko\r\n\
         DTSTART:{day}T140000Z\r\nDTEND:{day}T144500Z\r\nSUMMARY:{title}\r\n\
         ATTENDEE;CN=Anna:mailto:anna@kiko.example\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
    )
}

fn gym_every_day(day: jiff::civil::Date) -> String {
    let day = day.strftime("%Y%m%d");
    format!(
        "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:gym\r\nDTSTART:{day}T180000Z\r\nDURATION:PT1H\r\n\
         RRULE:FREQ=DAILY;COUNT=30\r\nSUMMARY:Gym\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
    )
}

async fn signed_in() -> Setup {
    let server = FakeCalendarServer::start().await;
    let today = ZonedDateTime::now().date();
    server.put_event(CALL_PATH, &call_with_kiko(today, "Call with Kiko"));
    server.put_event("/calendars/me/work/gym.ics", &gym_every_day(today));
    let profile = tempfile::tempdir().unwrap();
    let mut scritto = Scritto::open(profile.path()).unwrap();
    scritto.keep_passwords_in_memory();
    let scritto = Arc::new(scritto);
    scritto
        .add_calendar_account(NewCalendarAccount {
            provider: "caldav".to_owned(),
            user_name: USER_NAME.to_owned(),
            password: PASSWORD.to_owned(),
            server_address: server.address.clone(),
        })
        .await
        .unwrap();
    Setup {
        _profile: profile,
        scritto,
        server,
        today,
    }
}

impl Setup {
    fn week(&self) -> CalendarScreen {
        let view = CalendarView {
            kind: "week".to_owned(),
            day: self.today.to_string(),
        };
        self.scritto.read_calendar_screen(&view).unwrap()
    }

    fn titles_today(&self) -> Vec<String> {
        let week = self.week();
        let today = week.days.iter().find(|day| day.is_today).unwrap();
        today.timed_events.iter().map(|event| event.title.clone()).collect()
    }

    fn event_id(&self, title: &str) -> String {
        let week = self.week();
        let today = week.days.iter().find(|day| day.is_today).unwrap();
        today
            .timed_events
            .iter()
            .find(|event| event.title == title)
            .unwrap()
            .event_id
            .clone()
    }

    async fn sync(&self) {
        let account_id = self.week().calendar_accounts[0].calendar_account_id.clone();
        self.scritto.sync_calendar_account_once(&account_id).await.unwrap();
    }

    fn rename(&self, event_id: &str, title: &str) {
        let detail = self.scritto.read_event_detail(event_id).unwrap().unwrap();
        let changes = EventChanges {
            calendar_id: detail.calendar_id,
            title: title.to_owned(),
            day: detail.day,
            starts: detail.starts,
            ends: detail.ends,
            is_all_day: detail.is_all_day,
            location: detail.location,
            notes: detail.notes,
            alert_minutes_before: detail.alert_minutes_before,
        };
        self.scritto.save_event(event_id, &changes).unwrap();
    }
}

#[tokio::test]
async fn adding_an_account_finds_its_calendars_and_events() {
    let setup = signed_in().await;
    let week = setup.week();
    let calendars: Vec<(&str, &str, bool)> = week
        .calendars
        .iter()
        .map(|calendar| (calendar.name.as_str(), calendar.colour.as_str(), calendar.is_read_only))
        .collect();
    assert_eq!(calendars, [("Work", "#16A34A", false), ("Holidays", "#2f6bff", true)]);
    assert_eq!(setup.titles_today(), ["Call with Kiko", "Gym"]);
    let gym_days = week
        .days
        .iter()
        .filter(|day| day.timed_events.iter().any(|event| event.title == "Gym"));
    assert!(gym_days.count() >= 1);
}

#[tokio::test]
async fn a_wrong_password_adds_no_account() {
    let server = FakeCalendarServer::start().await;
    let profile = tempfile::tempdir().unwrap();
    let mut scritto = Scritto::open(profile.path()).unwrap();
    scritto.keep_passwords_in_memory();
    let added = Arc::new(scritto)
        .add_calendar_account(NewCalendarAccount {
            provider: "caldav".to_owned(),
            user_name: USER_NAME.to_owned(),
            password: "wrong".to_owned(),
            server_address: server.address.clone(),
        })
        .await;
    assert!(added.is_err());
}

#[tokio::test]
async fn changes_made_in_scritto_reach_the_server_with_what_scritto_does_not_show() {
    let setup = signed_in().await;
    setup.rename(&setup.event_id("Call with Kiko"), "Call with Kiko, phase 2");
    setup.sync().await;

    let on_the_server = setup.server.event_text(CALL_PATH).unwrap();
    assert!(on_the_server.contains("SUMMARY:Call with Kiko\\, phase 2"));
    assert!(on_the_server.contains("ATTENDEE;CN=Anna:mailto:anna@kiko.example"));
    setup.sync().await;
    assert_eq!(setup.titles_today(), ["Call with Kiko, phase 2", "Gym"]);
}

#[tokio::test]
async fn events_added_in_scritto_are_saved_on_the_server() {
    let setup = signed_in().await;
    setup
        .scritto
        .add_event(&NewEvent {
            title: "Lunch with Marco".to_owned(),
            day: setup.today.to_string(),
            starts: "12:30".to_owned(),
            from_message_id: None,
        })
        .unwrap();
    setup.sync().await;

    let new_paths: Vec<String> = setup
        .server
        .event_paths()
        .into_iter()
        .filter(|path| path.ends_with("scritto.app.ics"))
        .collect();
    assert_eq!(new_paths.len(), 1);
    assert!(new_paths[0].starts_with("/calendars/me/work/"));
    assert!(
        setup
            .server
            .event_text(&new_paths[0])
            .unwrap()
            .contains("SUMMARY:Lunch with Marco")
    );
    setup.sync().await;
    assert_eq!(
        setup
            .titles_today()
            .iter()
            .filter(|title| *title == "Lunch with Marco")
            .count(),
        1
    );
}

#[tokio::test]
async fn changes_and_removals_on_the_server_reach_scritto() {
    let setup = signed_in().await;
    setup
        .server
        .put_event(CALL_PATH, &call_with_kiko(setup.today, "Call with Kiko, moved"));
    setup.server.remove_event("/calendars/me/work/gym.ics");
    setup.sync().await;
    assert_eq!(setup.titles_today(), ["Call with Kiko, moved"]);
}

#[tokio::test]
async fn when_both_sides_changed_an_event_the_server_wins() {
    let setup = signed_in().await;
    setup.rename(&setup.event_id("Call with Kiko"), "Renamed in Scritto");
    setup
        .server
        .put_event(CALL_PATH, &call_with_kiko(setup.today, "Renamed on the phone"));
    setup.sync().await;
    assert_eq!(setup.titles_today(), ["Renamed on the phone", "Gym"]);
    assert!(
        setup
            .server
            .event_text(CALL_PATH)
            .unwrap()
            .contains("Renamed on the phone")
    );
}

#[tokio::test]
async fn a_deleted_event_stays_on_the_server_while_it_can_be_undone() {
    let setup = signed_in().await;
    let call = setup.event_id("Call with Kiko");
    setup
        .scritto
        .perform_user_action(UserAction::DeleteEvent { event_id: call })
        .unwrap();
    setup.sync().await;
    assert_eq!(setup.titles_today(), ["Gym"]);
    assert!(setup.server.event_text(CALL_PATH).is_some());

    setup.scritto.perform_user_action(UserAction::UndoLastAction).unwrap();
    assert_eq!(setup.titles_today(), ["Call with Kiko", "Gym"]);
}
