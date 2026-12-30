// Notifications, with org.freedesktop.Notifications, which every desktop has.
#include "desktop_linux.h"
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define SERVICE "org.freedesktop.Notifications"
#define PATH    "/org/freedesktop/Notifications"
#define SHOWN   128u

// What is shown, oldest first: the desktop's number for it, and Scritto's name. Under the lock of the app's connection.
typedef struct { dbus_uint32_t number; char *name; } Shown;
static Shown     g_shown[SHOWN];
static uint32_t  g_shown_count;
static DeskQueue g_presses;

static void forget(uint32_t i) {
    free(g_shown[i].name);
    memmove(g_shown + i, g_shown + i + 1, (--g_shown_count - i) * sizeof(Shown));
}

static uint32_t find_name(const char *name) {
    uint32_t i = 0;
    while (i < g_shown_count && strcmp(g_shown[i].name, name) != 0) i++;
    return i;
}

bool desk_notification_message(DBusMessage *m) {
    if (dbus_message_is_signal(m, SERVICE, "ActivationToken")) { // comes before the press it is for
        dbus_uint32_t of = 0;
        const char *token = "";
        if (dbus_message_get_args(m, NULL, DBUS_TYPE_UINT32, &of, DBUS_TYPE_STRING, &token, DBUS_TYPE_INVALID)) desk_keep_activation_token(token);
        return true;
    }
    bool pressed = dbus_message_is_signal(m, SERVICE, "ActionInvoked");
    if (!pressed && !dbus_message_is_signal(m, SERVICE, "NotificationClosed")) return false;
    DBusMessageIter at;
    dbus_uint32_t number = 0;
    if (!dbus_message_iter_init(m, &at) || dbus_message_iter_get_arg_type(&at) != DBUS_TYPE_UINT32) return true;
    dbus_message_iter_get_basic(&at, &number);
    for (uint32_t i = 0; i < g_shown_count; i++) {
        if (g_shown[i].number != number) continue;
        if (pressed) desk_queue_push(&g_presses, g_shown[i].name);
        forget(i);
        break;
    }
    return true;
}

// Whether the desktop reads the text as markup, in which "<" has to be written "&lt;".
static bool reads_markup(DBusConnection *bus) {
    static int known = -1;
    if (known >= 0) return known;
    DBusMessage *answer = desk_call(bus, desk_method(SERVICE, PATH, SERVICE, "GetCapabilities"), SOON_MS);
    if (!answer) return false;
    char **words = NULL;
    int count = 0;
    known = 0;
    if (dbus_message_get_args(answer, NULL, DBUS_TYPE_ARRAY, DBUS_TYPE_STRING, &words, &count, DBUS_TYPE_INVALID)) {
        for (int i = 0; i < count; i++) if (strcmp(words[i], "body-markup") == 0) known = 1;
        dbus_free_string_array(words);
    }
    dbus_message_unref(answer);
    return known;
}

// The text under the title: the second title, when there is one, on a line of its own.
static char *body_text(const char *subtitle, const char *body, bool markup) {
    char *text = NULL;
    size_t size = 0;
    FILE *out = open_memstream(&text, &size);
    if (!out) return NULL;
    const char *parts[2] = { subtitle, body };
    for (int i = 0; i < 2; i++) {
        for (const char *p = parts[i] ? parts[i] : ""; *p; p++) {
            if (markup && *p == '&') fputs("&amp;", out);
            else if (markup && *p == '<') fputs("&lt;", out);
            else if (markup && *p == '>') fputs("&gt;", out);
            else fputc(*p, out);
        }
        if (i == 0 && subtitle && body) fputc('\n', out);
    }
    fclose(out);
    return text;
}

int32_t blood_ui_desktop_notify(
    const uint8_t *title, uint64_t title_len, const uint8_t *body, uint64_t body_len, uint32_t has_subtitle, const uint8_t *subtitle, uint64_t subtitle_len,
    uint32_t has_identifier, const uint8_t *identifier, uint64_t identifier_len
) {
    char *title_text = desk_text(title, title_len, BLOOD_DESKTOP_MAX_INPUT_BYTES), *plain = desk_text(body, body_len, BLOOD_DESKTOP_MAX_INPUT_BYTES);
    char *under = has_subtitle ? desk_text(subtitle, subtitle_len, BLOOD_DESKTOP_MAX_INPUT_BYTES) : NULL;
    char *name = has_identifier ? desk_text(identifier, identifier_len, BLOOD_DESKTOP_MAX_INPUT_BYTES) : NULL;
    DBusConnection *bus = desk_lock_app();
    DBusMessage *call = bus ? desk_method(SERVICE, PATH, SERVICE, "Notify") : NULL;
    int32_t answer = bus ? BLOOD_DESKTOP_ERR_FAILED : BLOOD_DESKTOP_ERR_UNSUPPORTED;
    if (call) {
        uint32_t before = name ? find_name(name) : g_shown_count;
        dbus_uint32_t number = before < g_shown_count ? g_shown[before].number : 0u;
        dbus_int32_t as_the_desktop_likes = -1;
        char *text = body_text(under, plain, reads_markup(bus));
        DBusMessageIter at, actions, hints;
        dbus_message_iter_init_append(call, &at);
        desk_append_text(&at, "Scritto");
        dbus_message_iter_append_basic(&at, DBUS_TYPE_UINT32, &number);
        desk_append_text(&at, desk_app_id());
        desk_append_text(&at, title_text ? title_text : "");
        desk_append_text(&at, text ? text : "");
        dbus_message_iter_open_container(&at, DBUS_TYPE_ARRAY, "s", &actions);
        if (name) {
            desk_append_text(&actions, "default"); // a press on the notification itself
            desk_append_text(&actions, "Open");
        }
        dbus_message_iter_close_container(&at, &actions);
        desk_open_options(&at, &hints);
        if (*desk_app_id()) desk_option_text(&hints, "desktop-entry", desk_app_id());
        dbus_message_iter_close_container(&at, &hints);
        dbus_message_iter_append_basic(&at, DBUS_TYPE_INT32, &as_the_desktop_likes);
        free(text);
        DBusMessage *shown = desk_call(bus, call, SOON_MS);
        if (shown && dbus_message_get_args(shown, NULL, DBUS_TYPE_UINT32, &number, DBUS_TYPE_INVALID)) {
            answer = BLOOD_DESKTOP_OK;
            if (before < g_shown_count) forget(before);
            if (name) {
                if (g_shown_count == SHOWN) forget(0);
                g_shown[g_shown_count++] = (Shown){ .number = number, .name = name };
                name = NULL;
            }
        }
        if (shown) dbus_message_unref(shown);
    }
    desk_unlock_app();
    free(title_text); free(plain); free(under); free(name);
    return answer;
}

int32_t blood_ui_desktop_dismiss_notification(const uint8_t *identifier, uint64_t identifier_len) {
    char *name = desk_text(identifier, identifier_len, BLOOD_DESKTOP_MAX_INPUT_BYTES);
    if (!name) return BLOOD_DESKTOP_ERR_INVALID_ARG;
    DBusConnection *bus = desk_lock_app();
    uint32_t i = find_name(name);
    if (bus && i < g_shown_count) {
        DBusMessage *call = desk_method(SERVICE, PATH, SERVICE, "CloseNotification");
        if (call) dbus_message_append_args(call, DBUS_TYPE_UINT32, &g_shown[i].number, DBUS_TYPE_INVALID);
        DBusMessage *answer = desk_call(bus, call, SOON_MS);
        if (answer) dbus_message_unref(answer);
        forget(i);
    }
    desk_unlock_app();
    free(name);
    return bus ? BLOOD_DESKTOP_OK : BLOOD_DESKTOP_ERR_UNSUPPORTED;
}

int32_t blood_ui_desktop_poll_notification_click(uint64_t *out_token, uint64_t *out_len) {
    return desk_poll(&g_presses, out_token, out_len);
}
