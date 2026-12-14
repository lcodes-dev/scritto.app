package core

// Keeping calendars on CalDAV servers in step: changes made in Scritto are
// sent first, then calendars whose version changed are read again. When the
// same event was changed on both sides, the server's version wins.

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Events are read from a year back to two years ahead.
const (
	calendarDaysBack  = 366
	calendarDaysAhead = 2 * 366
)

type NewCalendarAccount struct {
	// Provider is "icloud", "fastmail" or "caldav".
	Provider string `json:"provider"`
	UserName string `json:"userName"`
	Password string `json:"password"`
	// ServerAddress is only for "caldav": the server's address.
	ServerAddress string `json:"serverAddress"`
}

// calendarStartAddress is where the account's calendars are found.
func calendarStartAddress(provider string, userName string, typedAddress string) string {
	switch {
	case provider == "google":
		return "https://apidata.googleusercontent.com/caldav/v2/" + userName + "/user"
	case provider == "icloud":
		return "https://caldav.icloud.com/"
	case provider == "fastmail":
		return "https://caldav.fastmail.com/"
	case strings.Contains(typedAddress, "://"):
		return strings.TrimSpace(typedAddress)
	}
	return "https://" + strings.TrimSpace(typedAddress)
}

// findCalendarAccount is the calendar account already in Scritto for this provider and user name, or "".
func findCalendarAccount(runner sqlRunner, provider string, userName string) (string, error) {
	var accountID string
	_, err := queryOptional(runner, "SELECT id FROM calendar_accounts WHERE provider = ?1 AND user_name = ?2 COLLATE NOCASE",
		[]any{provider, userName}, &accountID)
	return accountID, err
}

func insertCalendarAccount(runner sqlRunner, provider string, serverAddress string, userName string) (string, error) {
	accountID := newUlid()
	_, err := runner.Exec(`INSERT INTO calendar_accounts (id, provider, server_address, user_name, created_at)
         VALUES (?1, ?2, ?3, ?4, unixepoch())`, accountID, provider, serverAddress, userName)
	return accountID, err
}

// readCalendarAccount returns the account's provider, server address and user name.
func readCalendarAccount(runner sqlRunner, accountID string) (provider string, serverAddress string, userName string, err error) {
	err = runner.QueryRow("SELECT provider, server_address, user_name FROM calendar_accounts WHERE id = ?1", accountID).
		Scan(&provider, &serverAddress, &userName)
	return
}

func calendarAccountsToSync(runner sqlRunner) ([]string, error) {
	return queryStrings(runner, "SELECT id FROM calendar_accounts ORDER BY created_at")
}

func recordCalendarSyncResult(runner sqlRunner, accountID string, problem *string) error {
	_, err := runner.Exec("UPDATE calendar_accounts SET sync_problem = ?2 WHERE id = ?1", accountID, problem)
	return err
}

// findCalendarsOfAccount looks for the calendar home once and keeps it on the account. When the
// calendars can't be read there, it is looked for again on the next pass.
func findCalendarsOfAccount(ctx context.Context, runner sqlRunner, accountID string, serverAddress string, signIn CalendarSignIn) ([]RemoteCalendar, error) {
	var keptHome sql.NullString
	if err := runner.QueryRow("SELECT calendar_home_address FROM calendar_accounts WHERE id = ?1", accountID).Scan(&keptHome); err != nil {
		return nil, err
	}
	var home *url.URL
	var err error
	if keptHome.Valid {
		home, err = url.Parse(keptHome.String)
	} else {
		home, err = findCalendarHome(ctx, serverAddress, signIn)
	}
	if err != nil {
		return nil, err
	}
	calendars, err := calendarsInHome(ctx, home, signIn)
	keptHome = sql.NullString{String: home.String(), Valid: err == nil}
	if _, saveError := runner.Exec("UPDATE calendar_accounts SET calendar_home_address = ?2 WHERE id = ?1", accountID, keptHome); saveError != nil {
		return nil, saveError
	}
	return calendars, err
}

// syncCalendarAccount is one sync pass. Returns whether anything changed.
func syncCalendarAccount(ctx context.Context, scritto *Scritto, accountID string, signIn CalendarSignIn, zone *time.Location) (bool, error) {
	_, serverAddress, _, err := readCalendarAccount(scritto.changes, accountID)
	if err != nil {
		return false, err
	}
	uploadedAnything, err := uploadCalendarChanges(ctx, scritto, accountID, signIn)
	if err != nil {
		return false, err
	}
	remoteCalendars, err := findCalendarsOfAccount(ctx, scritto.changes, accountID, serverAddress, signIn)
	if err != nil {
		return false, err
	}
	calendarsToRead, err := saveRemoteCalendars(scritto.changes, accountID, remoteCalendars)
	if err != nil {
		return false, err
	}
	now := time.Now().Unix()
	for _, toRead := range calendarsToRead {
		events, err := readRemoteEvents(ctx, toRead.calendar.Address, signIn, now-calendarDaysBack*86_400, now+calendarDaysAhead*86_400)
		if err != nil {
			return false, err
		}
		if err := saveRemoteEvents(scritto.changes, toRead.calendarID, events, zone); err != nil {
			return false, err
		}
		if _, err := scritto.changes.Exec("UPDATE calendars SET remote_version = ?2 WHERE id = ?1", toRead.calendarID, toRead.calendar.Version); err != nil {
			return false, err
		}
	}
	return uploadedAnything || len(calendarsToRead) > 0, nil
}

type calendarToRead struct {
	calendarID string
	calendar   RemoteCalendar
}

// saveRemoteCalendars adds new calendars, updates the others and removes those gone from the
// server. Returns the calendars whose events changed.
func saveRemoteCalendars(runner sqlRunner, accountID string, remoteCalendars []RemoteCalendar) ([]calendarToRead, error) {
	var calendarsToRead []calendarToRead
	for _, remote := range remoteCalendars {
		var calendarID, version string
		found, err := queryOptional(runner, "SELECT id, remote_version FROM calendars WHERE calendar_account_id = ?1 AND remote_address = ?2",
			[]any{accountID, remote.Address}, &calendarID, &version)
		if err != nil {
			return nil, err
		}
		if found {
			if _, err := runner.Exec("UPDATE calendars SET name = ?2, is_read_only = ?3 WHERE id = ?1", calendarID, remote.Name, remote.IsReadOnly); err != nil {
				return nil, err
			}
			if version == remote.Version && version != "" {
				continue
			}
		} else {
			calendarID = newUlid()
			colour := ""
			if remote.Colour != nil {
				colour = *remote.Colour
			} else if colour, err = unusedColour(runner, "calendars"); err != nil {
				return nil, err
			}
			if _, err := runner.Exec(`INSERT INTO calendars (id, calendar_account_id, name, colour, remote_address, is_read_only,
                                            created_at)
                     VALUES (?1, ?2, ?3, ?4, ?5, ?6, unixepoch())`,
				calendarID, accountID, remote.Name, colour, remote.Address, remote.IsReadOnly); err != nil {
				return nil, err
			}
		}
		calendarsToRead = append(calendarsToRead, calendarToRead{calendarID: calendarID, calendar: remote})
	}
	type localCalendar struct{ id, address string }
	localCalendars, err := queryAll(runner, func(rows *sql.Rows) (localCalendar, error) {
		var calendar localCalendar
		return calendar, rows.Scan(&calendar.id, &calendar.address)
	}, "SELECT id, remote_address FROM calendars WHERE calendar_account_id = ?1", accountID)
	if err != nil {
		return nil, err
	}
	for _, local := range localCalendars {
		if !slices.ContainsFunc(remoteCalendars, func(remote RemoteCalendar) bool { return remote.Address == local.address }) {
			if _, err := runner.Exec("DELETE FROM calendars WHERE id = ?1", local.id); err != nil {
				return nil, err
			}
		}
	}
	return calendarsToRead, nil
}

// saveRemoteEvents replaces the events that changed on the server and removes those gone from
// it, except events changed in Scritto that are still waiting to be sent.
func saveRemoteEvents(database *sql.DB, calendarID string, remoteEvents []RemoteEvent, zone *time.Location) error {
	return inTransaction(database, func(transaction *sql.Tx) error {
		for _, remote := range remoteEvents {
			var localETag sql.NullString
			var waitsForUpload sql.NullBool
			if err := transaction.QueryRow("SELECT max(remote_etag), max(needs_upload) FROM events WHERE calendar_id = ?1 AND remote_address = ?2",
				calendarID, remote.Address).Scan(&localETag, &waitsForUpload); err != nil {
				return err
			}
			isUnchanged := remote.ETag != "" && localETag.Valid && localETag.String == remote.ETag
			if isUnchanged || waitsForUpload.Valid && waitsForUpload.Bool {
				continue
			}
			calendarObject, isParsed := parseCalendar(remote.ICalText)
			if !isParsed {
				continue
			}
			// Links to emails and to-dos stay with the event's uid.
			type eventLinks struct {
				uid           string
				fromMessageID sql.NullString
				todoID        sql.NullString
			}
			links, err := queryAll(transaction, func(rows *sql.Rows) (eventLinks, error) {
				var link eventLinks
				return link, rows.Scan(&link.uid, &link.fromMessageID, &link.todoID)
			}, "SELECT uid, from_message_id, todo_id FROM events WHERE calendar_id = ?1 AND remote_address = ?2", calendarID, remote.Address)
			if err != nil {
				return err
			}
			if _, err := transaction.Exec("DELETE FROM events WHERE calendar_id = ?1 AND remote_address = ?2", calendarID, remote.Address); err != nil {
				return err
			}
			for _, event := range eventsIn(calendarObject, zone) {
				var fromMessageID, todoID sql.NullString
				for _, link := range links {
					if link.uid == event.uid {
						fromMessageID, todoID = link.fromMessageID, link.todoID
						break
					}
				}
				var skippedStarts []string
				for _, start := range event.skippedStarts {
					skippedStarts = append(skippedStarts, strconv.FormatInt(start, 10))
				}
				if _, err := transaction.Exec(`INSERT INTO events (id, calendar_id, uid, title, starts_at, ends_at, is_all_day, time_zone, location,
	                                     notes, repeat_rule, repeats_until, skipped_starts, is_changed_repeat,
	                                     alert_minutes_before, from_message_id, todo_id, remote_address, remote_etag,
	                                     ical_text, updated_at)
	                 VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11, ?12, ?13, ?14, ?15, ?16, ?17, ?18, ?19, ?20,
	                         unixepoch())`,
					newUlid(), calendarID, event.uid, event.title, event.startsAt, event.endsAt, event.isAllDay, event.timeZone,
					event.location, event.notes, event.repeatRule, event.repeatsUntil, strings.Join(skippedStarts, " "),
					event.isChangedRepeat, event.alertMinutesBefore, fromMessageID, todoID, remote.Address, remote.ETag,
					remote.ICalText); err != nil {
					return err
				}
			}
		}
		onTheServer := map[string]bool{}
		for _, remote := range remoteEvents {
			onTheServer[remote.Address] = true
		}
		localAddresses, err := queryStrings(transaction, `SELECT DISTINCT remote_address FROM events
	         WHERE calendar_id = ?1 AND remote_address IS NOT NULL AND needs_upload = 0`, calendarID)
		if err != nil {
			return err
		}
		for _, address := range localAddresses {
			if !onTheServer[address] {
				if _, err := transaction.Exec("DELETE FROM events WHERE calendar_id = ?1 AND remote_address = ?2", calendarID, address); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

type eventToUpload struct {
	eventID         string
	calendarAddress string
	remoteAddress   *string
	etag            *string
	icalText        string
	isDeleted       bool
	updatedAt       int64
	event           eventToWrite
}

// uploadCalendarChanges sends events changed, added or deleted in Scritto. Returns whether there were any.
// An event the server refuses keeps the reason and the others still go. A refused deletion is
// deleted here all the same, so the event comes back from the server.
func uploadCalendarChanges(ctx context.Context, scritto *Scritto, accountID string, signIn CalendarSignIn) (bool, error) {
	eventsToUpload, err := readEventsToUpload(scritto.changes, accountID)
	if err != nil {
		return false, err
	}
	var refused eventRefusedError
	for _, upload := range eventsToUpload {
		if upload.isDeleted {
			if upload.remoteAddress != nil {
				if err := deleteRemoteEvent(ctx, *upload.remoteAddress, upload.etag, signIn); err != nil && !errors.As(err, &refused) {
					return false, err
				}
			}
			if _, err := scritto.changes.Exec("DELETE FROM events WHERE id = ?1", upload.eventID); err != nil {
				return false, err
			}
			continue
		}
		var address string
		var etag *string
		if upload.remoteAddress != nil {
			address, etag = *upload.remoteAddress, upload.etag
		} else if address, err = newEventAddress(upload.calendarAddress, upload.event.uid); err != nil {
			return false, err
		}
		icalText := calendarTextFor(upload.event, upload.icalText, time.Now())
		newETag, changedOnTheServer, err := uploadEvent(ctx, address, icalText, etag, signIn)
		if errors.As(err, &refused) && upload.remoteAddress == nil && upload.icalText == "" {
			// Google keeps the meetings Gmail found in mail under their own ID, out of sight, and refuses a second
			// event with it: the event goes up with an ID of its own.
			upload.event.uid = newUlid() + "@scritto.app"
			if address, err = newEventAddress(upload.calendarAddress, upload.event.uid); err != nil {
				return false, err
			}
			icalText = calendarTextFor(upload.event, upload.icalText, time.Now())
			newETag, changedOnTheServer, err = uploadEvent(ctx, address, icalText, etag, signIn)
			if err == nil {
				if _, err = scritto.changes.Exec("UPDATE events SET uid = ?2 WHERE id = ?1", upload.eventID, upload.event.uid); err != nil {
					return false, err
				}
			}
		}
		if errors.As(err, &refused) {
			_, err = scritto.changes.Exec("UPDATE events SET needs_upload = 0, upload_problem = ?2 WHERE id = ?1", upload.eventID, refused.Error())
			if err != nil {
				return false, err
			}
			continue
		}
		if err != nil {
			return false, err
		}
		if changedOnTheServer {
			_, err = scritto.changes.Exec("UPDATE events SET needs_upload = 0, remote_etag = NULL WHERE id = ?1", upload.eventID)
		} else {
			_, err = scritto.changes.Exec(`UPDATE events SET remote_address = ?2, remote_etag = ?3, ical_text = ?4, needs_upload = 0
                     WHERE id = ?1 AND updated_at = ?5`, upload.eventID, address, newETag, icalText, upload.updatedAt)
		}
		if err != nil {
			return false, err
		}
	}
	return len(eventsToUpload) > 0, nil
}

// readEventsToUpload: deleted events wait until they can't be undone any more.
func readEventsToUpload(runner sqlRunner, accountID string) ([]eventToUpload, error) {
	return queryAll(runner, func(rows *sql.Rows) (eventToUpload, error) {
		var upload eventToUpload
		var remoteAddress, etag sql.NullString
		var alertMinutesBefore sql.NullInt64
		err := rows.Scan(&upload.eventID, &upload.calendarAddress, &remoteAddress, &etag, &upload.icalText, &upload.isDeleted,
			&upload.updatedAt, &upload.event.uid, &upload.event.title, &upload.event.startsAt, &upload.event.endsAt,
			&upload.event.isAllDay, &upload.event.location, &upload.event.notes, &alertMinutesBefore)
		if remoteAddress.Valid {
			upload.remoteAddress = &remoteAddress.String
		}
		if etag.Valid {
			upload.etag = &etag.String
		}
		if alertMinutesBefore.Valid {
			upload.event.alertMinutesBefore = &alertMinutesBefore.Int64
		}
		return upload, err
	}, `SELECT events.id, calendars.remote_address, events.remote_address, events.remote_etag, events.ical_text,
                events.deleted_at IS NOT NULL, events.updated_at, events.uid, events.title, events.starts_at,
                events.ends_at, events.is_all_day, events.location, events.notes, events.alert_minutes_before
         FROM events JOIN calendars ON calendars.id = events.calendar_id
         WHERE calendars.calendar_account_id = ?1 AND events.needs_upload
           AND coalesce(events.deleted_at, 0) <= ?2`, accountID, time.Now().Unix()-secondsToUndoSend)
}

// eventsWaitToUpload is whether the person changed an event that is still to be saved on its server.
// Deletions wait until they can't be undone; nextDeletionToSendAt says when.
func eventsWaitToUpload(runner sqlRunner) (bool, error) {
	var waits bool
	err := runner.QueryRow("SELECT EXISTS (SELECT 1 FROM events WHERE needs_upload AND deleted_at IS NULL)").Scan(&waits)
	return waits, err
}

// nextDeletionToSendAt is when the next deleted event can't be undone any more and should be sent.
func nextDeletionToSendAt(runner sqlRunner) (*int64, error) {
	var next sql.NullInt64
	if err := runner.QueryRow("SELECT min(deleted_at) + ?1 FROM events WHERE needs_upload AND deleted_at IS NOT NULL", secondsToUndoSend).Scan(&next); err != nil || !next.Valid {
		return nil, err
	}
	return &next.Int64, nil
}
