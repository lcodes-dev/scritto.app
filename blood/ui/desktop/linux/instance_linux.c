// One Scritto at a time. The first one owns the app's id on the session bus, and answers org.freedesktop.Application
// there. A second start, such as a mailto: link that another app opens, gives it the link and stops.
#include "desktop_linux.h"
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define APPLICATION "org.freedesktop.Application"

static char      g_app_id[256];
static DeskQueue g_opened; // links, and "" for a start without one, written as "-" since a result can't be empty

const char *desk_app_id(void) { return g_app_id; }

static void path_of_id(char *out, size_t cap) {
    snprintf(out, cap, "/%s", g_app_id);
    for (char *p = out; *p; p++) if (*p == '.') *p = '/';
}

// The options of the call are its last argument, with the token among them.
static void keep_token_of(DBusMessage *m) {
    DBusMessageIter at, options, option, value;
    if (!dbus_message_iter_init(m, &at)) return;
    while (dbus_message_iter_has_next(&at)) dbus_message_iter_next(&at);
    if (dbus_message_iter_get_arg_type(&at) != DBUS_TYPE_ARRAY || dbus_message_iter_get_element_type(&at) != DBUS_TYPE_DICT_ENTRY) return;
    for (dbus_message_iter_recurse(&at, &options); dbus_message_iter_get_arg_type(&options) == DBUS_TYPE_DICT_ENTRY; dbus_message_iter_next(&options)) {
        const char *name = "", *token = "";
        dbus_message_iter_recurse(&options, &option);
        if (dbus_message_iter_get_arg_type(&option) != DBUS_TYPE_STRING) return;
        dbus_message_iter_get_basic(&option, &name);
        dbus_message_iter_next(&option);
        dbus_message_iter_recurse(&option, &value);
        if (strcmp(name, "activation-token") != 0 || dbus_message_iter_get_arg_type(&value) != DBUS_TYPE_STRING) continue;
        dbus_message_iter_get_basic(&value, &token);
        desk_keep_activation_token(token);
    }
}

bool desk_instance_message(DBusConnection *bus, DBusMessage *m) {
    bool opens = dbus_message_is_method_call(m, APPLICATION, "Open");
    if (!opens && !dbus_message_is_method_call(m, APPLICATION, "Activate")) return false;
    char **links = NULL;
    int count = 0;
    if (opens) dbus_message_get_args(m, NULL, DBUS_TYPE_ARRAY, DBUS_TYPE_STRING, &links, &count, DBUS_TYPE_INVALID);
    for (int i = 0; i < count; i++) if (*links[i]) desk_queue_push(&g_opened, links[i]);
    if (count == 0) desk_queue_push(&g_opened, "-");
    if (links) dbus_free_string_array(links);
    keep_token_of(m);
    DBusMessage *answer = dbus_message_new_method_return(m);
    if (answer) {
        dbus_connection_send(bus, answer, NULL);
        dbus_connection_flush(bus);
        dbus_message_unref(answer);
    }
    return true;
}

static bool give_to_first(DBusConnection *bus, const char *link) {
    char path[300];
    path_of_id(path, sizeof(path));
    DBusMessage *call = desk_method(g_app_id, path, APPLICATION, link ? "Open" : "Activate");
    if (!call) return false;
    DBusMessageIter at, links, details;
    dbus_message_iter_init_append(call, &at);
    if (link) {
        dbus_message_iter_open_container(&at, DBUS_TYPE_ARRAY, "s", &links);
        desk_append_text(&links, link);
        dbus_message_iter_close_container(&at, &links);
    }
    desk_open_options(&at, &details);
    const char *token = getenv("XDG_ACTIVATION_TOKEN");
    if (token) desk_option_text(&details, "activation-token", token);
    dbus_message_iter_close_container(&at, &details);
    DBusMessage *answer = desk_call(bus, call, SOON_MS);
    if (answer) dbus_message_unref(answer);
    return answer != NULL;
}

int32_t blood_ui_desktop_start(const uint8_t *app_id, uint64_t app_id_len, const uint8_t *link, uint64_t link_len) {
    char *id = desk_text(app_id, app_id_len, sizeof(g_app_id) - 1u), *first = desk_text(link, link_len, BLOOD_DESKTOP_MAX_URL_BYTES);
    if (!id || !dbus_validate_bus_name(id, NULL)) {
        free(id); free(first);
        return BLOOD_DESKTOP_ERR_INVALID_ARG;
    }
    int32_t answer = BLOOD_DESKTOP_OK;
    DBusConnection *bus = desk_lock_app();
    snprintf(g_app_id, sizeof(g_app_id), "%s", id);
    // Without a session bus the app starts all the same.
    int owner = bus ? dbus_bus_request_name(bus, id, DBUS_NAME_FLAG_DO_NOT_QUEUE, NULL) : -1;
    if (owner == DBUS_REQUEST_NAME_REPLY_EXISTS && give_to_first(bus, first)) answer = BLOOD_DESKTOP_CANCELLED;
    else if (first) desk_queue_push(&g_opened, first);
    desk_unlock_app();
    free(id); free(first);
    return answer;
}

int32_t blood_ui_desktop_poll_opened(uint64_t *out_token, uint64_t *out_len) {
    return desk_poll(&g_opened, out_token, out_len);
}
