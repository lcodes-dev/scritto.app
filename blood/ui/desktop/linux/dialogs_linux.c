// Choosing files, with the dialog of the person's own desktop: org.freedesktop.portal.FileChooser, which GNOME, KDE and
// Flatpak have. Each call waits until the dialog closes, so call it away from the window's thread.
#include "desktop_linux.h"
#include <ctype.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

#define PORTAL  "org.freedesktop.portal.Desktop"
#define REQUEST "org.freedesktop.portal.Request"

// The kinds of file that can be chosen: a(sa(us)), one kind with a pattern for each ending.
static void option_endings(DBusMessageIter *options, const char *endings) {
    DBusMessageIter entry, value, kinds, kind, patterns, one;
    desk_open_option(options, "filters", "a(sa(us))", &entry, &value);
    dbus_message_iter_open_container(&value, DBUS_TYPE_ARRAY, "(sa(us))", &kinds);
    dbus_message_iter_open_container(&kinds, DBUS_TYPE_STRUCT, NULL, &kind);
    char *rest = strdup(endings), *place = NULL, name[512] = "";
    for (char *e = strtok_r(rest, "\n", &place); e; e = strtok_r(NULL, "\n", &place)) {
        size_t at = strlen(name);
        snprintf(name + at, sizeof(name) - at, "%s.%s", at ? ", " : "", e);
    }
    free(rest);
    desk_append_text(&kind, name);
    dbus_message_iter_open_container(&kind, DBUS_TYPE_ARRAY, "(us)", &patterns);
    rest = strdup(endings);
    for (char *e = strtok_r(rest, "\n", &place); e; e = strtok_r(NULL, "\n", &place)) {
        // In small letters or capitals, as "*.[pP][nN][gG]".
        char pattern[256] = "*.";
        size_t at = 2u;
        for (; *e && at + 5u < sizeof(pattern); e++) {
            if (isalpha((unsigned char)*e)) at += (size_t)sprintf(pattern + at, "[%c%c]", tolower((unsigned char)*e), toupper((unsigned char)*e));
            else pattern[at++] = *e;
        }
        pattern[at] = 0;
        dbus_uint32_t is_pattern = 0;
        dbus_message_iter_open_container(&patterns, DBUS_TYPE_STRUCT, NULL, &one);
        dbus_message_iter_append_basic(&one, DBUS_TYPE_UINT32, &is_pattern);
        desk_append_text(&one, pattern);
        dbus_message_iter_close_container(&patterns, &one);
    }
    free(rest);
    dbus_message_iter_close_container(&kind, &patterns);
    dbus_message_iter_close_container(&kinds, &kind);
    dbus_message_iter_close_container(&value, &kinds);
    desk_close_option(options, &entry, &value);
}

// The paths in a Response, with a NUL between them.
static int32_t paths_of(DBusMessage *m, uint64_t *out_token, uint64_t *out_len) {
    DBusMessageIter at, options, entry, value, uris;
    dbus_uint32_t outcome = 2;
    if (!dbus_message_iter_init(m, &at) || dbus_message_iter_get_arg_type(&at) != DBUS_TYPE_UINT32) return BLOOD_DESKTOP_ERR_FAILED;
    dbus_message_iter_get_basic(&at, &outcome);
    if (outcome != 0u) return outcome == 1u ? BLOOD_DESKTOP_CANCELLED : BLOOD_DESKTOP_ERR_FAILED;
    if (!dbus_message_iter_next(&at) || dbus_message_iter_get_arg_type(&at) != DBUS_TYPE_ARRAY) return BLOOD_DESKTOP_ERR_FAILED;
    char *paths = NULL;
    size_t size = 0;
    FILE *all = open_memstream(&paths, &size);
    if (!all) return BLOOD_DESKTOP_ERR_FAILED;
    for (dbus_message_iter_recurse(&at, &options); dbus_message_iter_get_arg_type(&options) == DBUS_TYPE_DICT_ENTRY; dbus_message_iter_next(&options)) {
        const char *key = "";
        dbus_message_iter_recurse(&options, &entry);
        dbus_message_iter_get_basic(&entry, &key);
        dbus_message_iter_next(&entry);
        dbus_message_iter_recurse(&entry, &value);
        if (strcmp(key, "uris") != 0 || dbus_message_iter_get_arg_type(&value) != DBUS_TYPE_ARRAY) continue;
        for (dbus_message_iter_recurse(&value, &uris); dbus_message_iter_get_arg_type(&uris) == DBUS_TYPE_STRING; dbus_message_iter_next(&uris)) {
            const char *uri = "";
            dbus_message_iter_get_basic(&uris, &uri);
            char *path = desk_path_of(uri);
            if (path) fprintf(all, "%s%c", path, 0);
            free(path);
        }
    }
    fclose(all);
    int32_t answer = size ? desk_result(paths, size - 1u, out_token, out_len) : BLOOD_DESKTOP_ERR_FAILED;
    free(paths);
    return answer;
}

// The place where the portal answers the request that is about to be made with 'token'.
static void request_path(DBusConnection *bus, const char *token, char *out, size_t cap) {
    snprintf(out, cap, "/org/freedesktop/portal/desktop/request/%s/%s", dbus_bus_get_unique_name(bus) + 1, token);
    for (char *p = out; *p; p++) if (*p == '.') *p = '_';
}

typedef struct {
    const uint8_t *text;
    uint64_t       len;
} Text;

static int32_t show(const char *method, Text title, Text prompt, Text dir, Text name, Text endings, uint32_t flags, uint64_t *out_token, uint64_t *out_len) {
    *out_token = *out_len = 0;
    DBusConnection *bus = desk_connect();
    DBusMessage *call = desk_method(PORTAL, "/org/freedesktop/portal/desktop", "org.freedesktop.portal.FileChooser", method);
    if (!bus || !call) {
        if (call) dbus_message_unref(call);
        desk_disconnect(bus);
        return BLOOD_DESKTOP_ERR_UNSUPPORTED;
    }
    dbus_bus_add_match(bus, "type='signal',interface='" REQUEST "',member='Response'", NULL);
    char path[512];
    request_path(bus, "scritto", path, sizeof(path));
    char *texts[5];
    Text given[5] = { title, prompt, dir, name, endings };
    for (int i = 0; i < 5; i++) texts[i] = desk_text(given[i].text, given[i].len, BLOOD_DESKTOP_MAX_INPUT_BYTES);
    DBusMessageIter at, options;
    dbus_message_iter_init_append(call, &at);
    desk_append_text(&at, ""); // No window to stay over: Wayland names one only through an extension that ui doesn't use.
    desk_append_text(&at, texts[0] ? texts[0] : "");
    desk_open_options(&at, &options);
    desk_option_text(&options, "handle_token", "scritto");
    if (texts[1]) desk_option_text(&options, "accept_label", texts[1]);
    if (texts[2]) desk_option_path(&options, "current_folder", texts[2]);
    if (texts[3]) desk_option_text(&options, "current_name", texts[3]);
    if (texts[4]) option_endings(&options, texts[4]);
    if (flags & BLOOD_DESKTOP_OPEN_MULTI) desk_option_bool(&options, "multiple", true);
    if ((flags & BLOOD_DESKTOP_OPEN_DIRS) && !(flags & BLOOD_DESKTOP_OPEN_FILES)) desk_option_bool(&options, "directory", true);
    dbus_message_iter_close_container(&at, &options);
    for (int i = 0; i < 5; i++) free(texts[i]);

    DBusMessage *begun = desk_call(bus, call, SOON_MS * 5);
    int32_t answer = begun ? BLOOD_DESKTOP_ERR_FAILED : BLOOD_DESKTOP_ERR_UNSUPPORTED;
    const char *handle = path;
    if (begun) dbus_message_get_args(begun, NULL, DBUS_TYPE_OBJECT_PATH, &handle, DBUS_TYPE_INVALID);
    for (bool waits = begun != NULL; waits && dbus_connection_read_write(bus, -1);) {
        for (DBusMessage *m; waits && (m = dbus_connection_pop_message(bus)); dbus_message_unref(m)) {
            if (dbus_message_is_signal(m, REQUEST, "Response") && (dbus_message_has_path(m, path) || dbus_message_has_path(m, handle))) {
                answer = paths_of(m, out_token, out_len);
                waits = false;
            } else if (dbus_message_is_signal(m, DBUS_INTERFACE_LOCAL, "Disconnected")) waits = false;
        }
    }
    if (begun) dbus_message_unref(begun);
    desk_disconnect(bus);
    return answer;
}

int32_t blood_ui_desktop_open_files(
    const uint8_t *title, uint64_t title_len, const uint8_t *prompt, uint64_t prompt_len, const uint8_t *dir, uint64_t dir_len,
    const uint8_t *exts_nl, uint64_t exts_nl_len, uint32_t flags, uint64_t *out_token, uint64_t *out_len
) {
    return show("OpenFile", (Text){ title, title_len }, (Text){ prompt, prompt_len }, (Text){ dir, dir_len }, (Text){ NULL, 0 },
                (Text){ exts_nl, exts_nl_len }, flags, out_token, out_len);
}

int32_t blood_ui_desktop_save_file(
    const uint8_t *title, uint64_t title_len, const uint8_t *prompt, uint64_t prompt_len, const uint8_t *dir, uint64_t dir_len,
    const uint8_t *default_name, uint64_t default_name_len, const uint8_t *exts_nl, uint64_t exts_nl_len, uint64_t *out_token, uint64_t *out_len
) {
    return show("SaveFile", (Text){ title, title_len }, (Text){ prompt, prompt_len }, (Text){ dir, dir_len }, (Text){ default_name, default_name_len },
                (Text){ exts_nl, exts_nl_len }, 0u, out_token, out_len);
}
