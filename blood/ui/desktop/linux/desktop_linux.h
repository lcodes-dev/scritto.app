// What the Linux files of ui.desktop share: calls over D-Bus, results for Blood, and the app's own connection.
// Scritto's, not Blood's: Blood 0.0.24 answers "unsupported" for all of it on Linux.
#pragma once
#ifndef _GNU_SOURCE
#define _GNU_SOURCE
#endif
#include "../desktop_abi.h"
#include <dbus/dbus.h>
#include <stdbool.h>
#include <stddef.h>

#define NO_TIME_LIMIT DBUS_TIMEOUT_INFINITE
#define SOON_MS       5000

// A NUL-ended copy of text from Blood. NULL when it is empty, too long or has a NUL in it.
char *desk_text(const uint8_t *bytes, uint64_t len, uint64_t most);

// Keeps bytes for blood_ui_desktop_result_copy.
int32_t desk_result(const void *bytes, size_t len, uint64_t *out_token, uint64_t *out_len);

// A connection of the caller's own, so that a dialog can wait on any thread. NULL without a session bus.
DBusConnection *desk_connect(void);
void            desk_disconnect(DBusConnection *bus);
// Sends a call and waits for its answer. NULL when it failed. Takes 'call' in any case.
DBusMessage    *desk_call(DBusConnection *bus, DBusMessage *call, int wait_ms);
DBusMessage    *desk_method(const char *to, const char *path, const char *interface, const char *name);
bool            desk_append_text(DBusMessageIter *at, const char *text);

// "key": <value> in a dictionary of variants, as most interfaces take their options.
void desk_open_options(DBusMessageIter *message, DBusMessageIter *options);
void desk_option_text(DBusMessageIter *options, const char *key, const char *text);
void desk_option_bool(DBusMessageIter *options, const char *key, bool value);
void desk_option_int64(DBusMessageIter *options, const char *key, int64_t value);
// Text as bytes with a NUL at the end, as portals take paths.
void desk_option_path(DBusMessageIter *options, const char *key, const char *path);
void desk_open_option(DBusMessageIter *options, const char *key, const char *type, DBusMessageIter *entry, DBusMessageIter *value);
void desk_close_option(DBusMessageIter *options, DBusMessageIter *entry, DBusMessageIter *value);

// The app's own connection, for what comes in at any time: presses on notifications, and a second start of the app.
// Lock it, use the connection (which may be NULL) and unlock it.
DBusConnection *desk_lock_app(void);
void            desk_unlock_app(void);
bool            desk_notification_message(DBusMessage *m); // whether it was one of theirs
bool            desk_instance_message(DBusConnection *bus, DBusMessage *m);
// Keeps what a Wayland desktop gives for bringing the window forward, for `blood_ui_bring_forward` in ui.
void            desk_keep_activation_token(const char *token);
// The app's id, such as "app.scritto.blood", once it has started; before that "".
const char     *desk_app_id(void);

// Texts that wait for Blood to ask for them: the oldest goes when there are too many.
typedef struct { char *texts[BLOOD_DESKTOP_NOTIF_CLICK_CAP]; uint32_t count; } DeskQueue;
void    desk_queue_push(DeskQueue *q, const char *text);
// Reads what has come in and gives the oldest of 'q'. It never waits, so the window can ask at every turn: while the
// connection is in use, or before the app has started, there is nothing.
int32_t desk_poll(DeskQueue *q, uint64_t *out_token, uint64_t *out_len);

// "file:///a%20b" for "/a b" and back. Free the answer. NULL for what isn't a file of this computer.
char *desk_uri_of(const char *path);
char *desk_path_of(const char *uri);

// Starts a program and doesn't wait for it.
bool desk_run(const char *program, const char *argument);
