// See desktop_linux.h.
#include "desktop_linux.h"
#include <ctype.h>
#include <errno.h>
#include <pthread.h>
#include <signal.h>
#include <spawn.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>
#include <sys/time.h>
#include <sys/wait.h>
#include <unistd.h>

extern char **environ;

char *desk_text(const uint8_t *bytes, uint64_t len, uint64_t most) {
    if (!bytes || len == 0u || len > most || memchr(bytes, 0, (size_t)len)) return NULL;
    return strndup((const char *)bytes, (size_t)len);
}

// ---- Results: a token is the address of one ----

typedef struct { size_t len; uint8_t bytes[]; } Result;

int32_t desk_result(const void *bytes, size_t len, uint64_t *out_token, uint64_t *out_len) {
    *out_token = 0;
    *out_len = 0;
    if (len == 0u) return BLOOD_DESKTOP_OK;
    Result *r = malloc(sizeof(Result) + len);
    if (!r) return BLOOD_DESKTOP_ERR_FAILED;
    r->len = len;
    memcpy(r->bytes, bytes, len);
    *out_token = (uint64_t)(uintptr_t)r;
    *out_len = len;
    return BLOOD_DESKTOP_OK;
}

uint64_t blood_ui_desktop_result_copy(uint64_t token, uint8_t *out, uint64_t out_cap) {
    const Result *r = (const Result *)(uintptr_t)token;
    if (!r || !out || out_cap < r->len) return 0;
    memcpy(out, r->bytes, r->len);
    return r->len;
}

void blood_ui_desktop_result_free(uint64_t token) { free((void *)(uintptr_t)token); }

// ---- D-Bus ----

DBusConnection *desk_connect(void) {
    dbus_threads_init_default();
    DBusConnection *bus = dbus_bus_get_private(DBUS_BUS_SESSION, NULL);
    if (bus) dbus_connection_set_exit_on_disconnect(bus, FALSE);
    return bus;
}

void desk_disconnect(DBusConnection *bus) {
    if (!bus) return;
    dbus_connection_close(bus);
    dbus_connection_unref(bus);
}

DBusMessage *desk_method(const char *to, const char *path, const char *interface, const char *name) {
    return dbus_message_new_method_call(to, path, interface, name);
}

DBusMessage *desk_call(DBusConnection *bus, DBusMessage *call, int wait_ms) {
    DBusMessage *answer = bus && call ? dbus_connection_send_with_reply_and_block(bus, call, wait_ms, NULL) : NULL;
    if (call) dbus_message_unref(call);
    return answer;
}

bool desk_append_text(DBusMessageIter *at, const char *text) { return dbus_message_iter_append_basic(at, DBUS_TYPE_STRING, &text); }

void desk_open_options(DBusMessageIter *message, DBusMessageIter *options) {
    dbus_message_iter_open_container(message, DBUS_TYPE_ARRAY, "{sv}", options);
}

void desk_open_option(DBusMessageIter *options, const char *key, const char *type, DBusMessageIter *entry, DBusMessageIter *value) {
    dbus_message_iter_open_container(options, DBUS_TYPE_DICT_ENTRY, NULL, entry);
    desk_append_text(entry, key);
    dbus_message_iter_open_container(entry, DBUS_TYPE_VARIANT, type, value);
}

void desk_close_option(DBusMessageIter *options, DBusMessageIter *entry, DBusMessageIter *value) {
    dbus_message_iter_close_container(entry, value);
    dbus_message_iter_close_container(options, entry);
}

static void option(DBusMessageIter *options, const char *key, int type, const void *data) {
    DBusMessageIter entry, value;
    desk_open_option(options, key, (const char[]){ (char)type, 0 }, &entry, &value);
    dbus_message_iter_append_basic(&value, type, data);
    desk_close_option(options, &entry, &value);
}

void desk_option_text(DBusMessageIter *options, const char *key, const char *text) { option(options, key, DBUS_TYPE_STRING, &text); }

void desk_option_bool(DBusMessageIter *options, const char *key, bool value) {
    dbus_bool_t b = value;
    option(options, key, DBUS_TYPE_BOOLEAN, &b);
}

void desk_option_int64(DBusMessageIter *options, const char *key, int64_t value) { option(options, key, DBUS_TYPE_INT64, &value); }

void desk_option_path(DBusMessageIter *options, const char *key, const char *path) {
    DBusMessageIter entry, value, bytes;
    desk_open_option(options, key, "ay", &entry, &value);
    dbus_message_iter_open_container(&value, DBUS_TYPE_ARRAY, "y", &bytes);
    dbus_message_iter_append_fixed_array(&bytes, DBUS_TYPE_BYTE, &path, (int)strlen(path) + 1);
    dbus_message_iter_close_container(&value, &bytes);
    desk_close_option(options, &entry, &value);
}

// ---- The app's own connection ----

static pthread_mutex_t g_app_mu = PTHREAD_MUTEX_INITIALIZER;
static DBusConnection *g_app;

DBusConnection *desk_lock_app(void) {
    pthread_mutex_lock(&g_app_mu);
    if (g_app && !dbus_connection_get_is_connected(g_app)) {
        desk_disconnect(g_app);
        g_app = NULL;
    }
    if (!g_app && (g_app = desk_connect())) {
        dbus_bus_add_match(g_app, "type='signal',interface='org.freedesktop.Notifications'", NULL);
    }
    return g_app;
}

void desk_unlock_app(void) { pthread_mutex_unlock(&g_app_mu); }

static void read_app(void) {
    if (!g_app) return;
    dbus_connection_read_write(g_app, 0);
    for (DBusMessage *m; (m = dbus_connection_pop_message(g_app)); dbus_message_unref(m)) {
        if (desk_notification_message(m) || desk_instance_message(g_app, m) || dbus_message_get_type(m) != DBUS_MESSAGE_TYPE_METHOD_CALL) continue;
        // Whoever asks for anything else shouldn't wait for an answer in vain.
        DBusMessage *no = dbus_message_new_error(m, DBUS_ERROR_UNKNOWN_METHOD, "Not known here");
        if (no) {
            dbus_connection_send(g_app, no, NULL);
            dbus_message_unref(no);
        }
    }
}

void desk_queue_push(DeskQueue *q, const char *text) {
    char *copy = strdup(text);
    if (!copy) return;
    if (q->count == BLOOD_DESKTOP_NOTIF_CLICK_CAP) {
        free(q->texts[0]);
        memmove(q->texts, q->texts + 1, --q->count * sizeof(q->texts[0]));
    }
    q->texts[q->count++] = copy;
}

int32_t desk_poll(DeskQueue *q, uint64_t *out_token, uint64_t *out_len) {
    char *text = NULL;
    if (pthread_mutex_trylock(&g_app_mu) == 0) {
        read_app();
        if (q->count > 0u) {
            text = q->texts[0];
            memmove(q->texts, q->texts + 1, --q->count * sizeof(q->texts[0]));
        }
        pthread_mutex_unlock(&g_app_mu);
    }
    int32_t answer = desk_result(text, text ? strlen(text) : 0u, out_token, out_len);
    free(text);
    return answer;
}

// ---- Files and programs ----

char *desk_uri_of(const char *path) {
    char *uri = malloc(strlen(path) * 3u + 8u);
    if (!uri) return NULL;
    char *at = stpcpy(uri, "file://");
    for (const unsigned char *p = (const unsigned char *)path; *p; p++) {
        if (isalnum(*p) || strchr("/-._~", *p)) *at++ = (char)*p;
        else at += sprintf(at, "%%%02X", *p);
    }
    *at = 0;
    return uri;
}

char *desk_path_of(const char *uri) {
    if (strncmp(uri, "file://", 7u) != 0) return NULL;
    const char *from = strchr(uri + 7, '/');
    char *path = from ? malloc(strlen(from) + 1u) : NULL;
    if (!path) return NULL;
    char *at = path;
    for (; *from; from++) {
        unsigned int byte = 0;
        if (*from == '%' && isxdigit((unsigned char)from[1]) && isxdigit((unsigned char)from[2]) && sscanf(from + 1, "%2x", &byte) == 1 && byte) {
            *at++ = (char)byte;
            from += 2;
        } else *at++ = *from;
    }
    *at = 0;
    return path;
}

static void *wait_for(void *pid) {
    waitpid((pid_t)(intptr_t)pid, NULL, 0);
    return NULL;
}

bool desk_run(const char *program, const char *argument) {
    pid_t pid = 0;
    char *const arguments[] = { (char *)program, (char *)argument, NULL };
    if (posix_spawnp(&pid, program, NULL, NULL, arguments, environ) != 0) return false;
    pthread_t thread;
    if (pthread_create(&thread, NULL, wait_for, (void *)(intptr_t)pid) == 0) pthread_detach(thread);
    return true;
}

extern char blood_ui_activation_token[256] __attribute__((weak));
void desk_keep_activation_token(const char *token) {
    if (&blood_ui_activation_token[0]) snprintf(blood_ui_activation_token, 256, "%s", token);
}

static int32_t open_outside(const uint8_t *what, uint64_t len) {
    char *text = desk_text(what, len, BLOOD_DESKTOP_MAX_INPUT_BYTES);
    if (!text) return BLOOD_DESKTOP_ERR_INVALID_ARG;
    bool ok = desk_run("xdg-open", text);
    free(text);
    return ok ? BLOOD_DESKTOP_OK : BLOOD_DESKTOP_ERR_FAILED;
}

int32_t blood_ui_desktop_open_url(const uint8_t *url, uint64_t len) { return open_outside(url, len); }
int32_t blood_ui_desktop_open_file(const uint8_t *path, uint64_t len) { return open_outside(path, len); }

int32_t blood_ui_desktop_reveal_file(const uint8_t *path, uint64_t path_len) {
    char *text = desk_text(path, path_len, BLOOD_DESKTOP_MAX_INPUT_BYTES);
    if (!text) return BLOOD_DESKTOP_ERR_INVALID_ARG;
    char *uri = desk_uri_of(text);
    DBusConnection *bus = uri ? desk_connect() : NULL;
    DBusMessage *call = desk_method("org.freedesktop.FileManager1", "/org/freedesktop/FileManager1", "org.freedesktop.FileManager1", "ShowItems");
    const char **uris = (const char **)&uri, *startup = "";
    if (call) dbus_message_append_args(call, DBUS_TYPE_ARRAY, DBUS_TYPE_STRING, &uris, 1, DBUS_TYPE_STRING, &startup, DBUS_TYPE_INVALID);
    DBusMessage *answer = desk_call(bus, call, SOON_MS);
    bool ok = answer != NULL;
    if (answer) dbus_message_unref(answer);
    desk_disconnect(bus);
    if (!ok) {
        // Without such a file manager, its folder opens.
        char *slash = strrchr(text, '/');
        if (slash) slash[slash == text ? 1 : 0] = 0;
        ok = desk_run("xdg-open", text);
    }
    free(uri);
    free(text);
    return ok ? BLOOD_DESKTOP_OK : BLOOD_DESKTOP_ERR_FAILED;
}

int32_t blood_ui_desktop_set_dock_badge(uint32_t has_label, const uint8_t *label, uint64_t label_len) {
    char *text = has_label ? desk_text(label, label_len, 32u) : NULL;
    int64_t count = text ? strtoll(text, NULL, 10) : 0;
    free(text);
    DBusConnection *bus = desk_lock_app();
    DBusMessage *m = bus && *desk_app_id() ? dbus_message_new_signal("/app/launcher", "com.canonical.Unity.LauncherEntry", "Update") : NULL;
    if (m) {
        char app[300];
        snprintf(app, sizeof(app), "application://%s.desktop", desk_app_id());
        DBusMessageIter at, options;
        dbus_message_iter_init_append(m, &at);
        desk_append_text(&at, app);
        desk_open_options(&at, &options);
        desk_option_int64(&options, "count", count);
        desk_option_bool(&options, "count-visible", count > 0);
        dbus_message_iter_close_container(&at, &options);
        dbus_connection_send(bus, m, NULL);
        dbus_connection_flush(bus);
        dbus_message_unref(m);
    }
    desk_unlock_app();
    return m ? BLOOD_DESKTOP_OK : BLOOD_DESKTOP_ERR_UNSUPPORTED;
}

// Makes the folder that `path` is in, and those above it.
static bool desk_make_folder_of(char *path) {
    for (char *at = strchr(path + 1, '/'); at; at = strchr(at + 1, '/')) {
        *at = 0;
        bool ok = mkdir(path, 0755) == 0 || errno == EEXIST;
        *at = '/';
        if (!ok) return false;
    }
    return true;
}

int32_t blood_ui_desktop_is_dark(uint32_t *out_dark) {
    if (!out_dark) return BLOOD_DESKTOP_ERR_INVALID_ARG;
    *out_dark = 0;
    return BLOOD_DESKTOP_ERR_UNSUPPORTED;
}

// Desktops look in the person's own icon folder before they take the icon that was installed for everyone.
int32_t blood_ui_desktop_set_app_icon(const uint8_t *svg, uint64_t svg_len) {
    const char *data = getenv("XDG_DATA_HOME"), *home = getenv("HOME");
    char app[256], theme[3000], path[4000], beside[4010];
    (void)desk_lock_app();
    snprintf(app, sizeof(app), "%s", desk_app_id());
    desk_unlock_app();
    if (!*app || (!(data && *data == '/') && !(home && *home == '/'))) return BLOOD_DESKTOP_ERR_UNSUPPORTED;
    int used = data && *data == '/' ? snprintf(theme, sizeof(theme), "%s/icons/hicolor", data) : snprintf(theme, sizeof(theme), "%s/.local/share/icons/hicolor", home);
    if (used < 0 || (size_t)used >= sizeof(theme)) return BLOOD_DESKTOP_ERR_FAILED;
    snprintf(path, sizeof(path), "%s/scalable/apps/%s.svg", theme, app);
    snprintf(beside, sizeof(beside), "%s.new", path);
    if (!desk_make_folder_of(path)) return BLOOD_DESKTOP_ERR_FAILED;
    FILE *file = fopen(beside, "wb");
    if (!file) return BLOOD_DESKTOP_ERR_FAILED;
    bool ok = fwrite(svg, 1, (size_t)svg_len, file) == svg_len;
    ok = fclose(file) == 0 && ok;
    if (!ok || rename(beside, path) != 0) {
        remove(beside);
        return BLOOD_DESKTOP_ERR_FAILED;
    }
    // Desktops notice a change by the time of the theme's folder.
    utimes(theme, NULL);
    return BLOOD_DESKTOP_OK;
}

// The clipboard on Linux belongs to a window: see Window.clipboard_read_as in ui.
int32_t blood_ui_desktop_clipboard_read_files(uint64_t *out_token, uint64_t *out_len) {
    *out_token = *out_len = 0;
    return BLOOD_DESKTOP_ERR_UNSUPPORTED;
}
int32_t blood_ui_desktop_clipboard_write_files(const uint8_t *paths, uint64_t len) {
    (void)paths; (void)len;
    return BLOOD_DESKTOP_ERR_UNSUPPORTED;
}
int32_t blood_ui_desktop_clipboard_read_png(uint64_t *out_token, uint64_t *out_len) {
    return blood_ui_desktop_clipboard_read_files(out_token, out_len);
}
int32_t blood_ui_desktop_clipboard_write_png(const uint8_t *png, uint64_t len) { return blood_ui_desktop_clipboard_write_files(png, len); }
