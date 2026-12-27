// Passwords, in the desktop's own store: org.freedesktop.secrets, which GNOME Keyring, KDE Wallet and KeePassXC have. The
// store may ask the person for its password, and a call waits for that, so call it away from the window's thread.
#include "desktop_linux.h"
#include "../darwin/keychain_darwin.h"
#include <stdlib.h>
#include <string.h>

#define SERVICE    "org.freedesktop.secrets"
#define ROOT       "/org/freedesktop/secrets"
#define DEFAULT    "/org/freedesktop/secrets/aliases/default"
#define INTERFACE  "org.freedesktop.Secret."

typedef struct {
    DBusConnection *bus;
    char           *session;
    char           *service_name, *account;
} Store;

static void close_store(Store *s) {
    desk_disconnect(s->bus);
    free(s->session); free(s->service_name); free(s->account);
}

// The first object path in a message, copied. NULL for none, which a store writes as "/".
static char *path_in(DBusMessage *m) {
    DBusMessageIter at, inside;
    const char *path = "/";
    if (!m || !dbus_message_iter_init(m, &at)) return NULL;
    do {
        DBusMessageIter *one = &at;
        if (dbus_message_iter_get_arg_type(&at) == DBUS_TYPE_ARRAY) {
            dbus_message_iter_recurse(&at, &inside);
            one = &inside;
        }
        if (dbus_message_iter_get_arg_type(one) == DBUS_TYPE_OBJECT_PATH) dbus_message_iter_get_basic(one, &path);
    } while (strcmp(path, "/") == 0 && dbus_message_iter_next(&at));
    return strcmp(path, "/") == 0 ? NULL : strdup(path);
}

static int32_t open_store(Store *s, const uint8_t *svc, uint64_t svc_len, const uint8_t *acct, uint64_t acct_len) {
    *s = (Store){ .service_name = desk_text(svc, svc_len, BLOOD_UI_CRED_MAX_KEY_BYTES), .account = desk_text(acct, acct_len, BLOOD_UI_CRED_MAX_KEY_BYTES) };
    if (!s->service_name || !s->account) return BLOOD_UI_CRED_ERR_INVALID_KEY;
    s->bus = desk_connect();
    if (!s->bus) return BLOOD_UI_CRED_ERR_FAILED;
    // "plain": the secret crosses the person's own session bus as it is. Whoever could listen there could ask the store too.
    DBusMessage *call = desk_method(SERVICE, ROOT, INTERFACE "Service", "OpenSession");
    if (call) {
        DBusMessageIter at, value;
        dbus_message_iter_init_append(call, &at);
        desk_append_text(&at, "plain");
        dbus_message_iter_open_container(&at, DBUS_TYPE_VARIANT, "s", &value);
        desk_append_text(&value, "");
        dbus_message_iter_close_container(&at, &value);
    }
    DBusMessage *answer = desk_call(s->bus, call, SOON_MS * 5);
    s->session = path_in(answer);
    if (answer) dbus_message_unref(answer);
    return s->session ? BLOOD_UI_CRED_OK : BLOOD_UI_CRED_ERR_FAILED;
}

// Lets the store ask the person something. False when they said no.
static bool ask(Store *s, const char *prompt) {
    if (!prompt) return true;
    dbus_bus_add_match(s->bus, "type='signal',interface='" INTERFACE "Prompt',member='Completed'", NULL);
    DBusMessage *call = desk_method(SERVICE, prompt, INTERFACE "Prompt", "Prompt");
    if (call) {
        DBusMessageIter at;
        dbus_message_iter_init_append(call, &at);
        desk_append_text(&at, "");
    }
    DBusMessage *begun = desk_call(s->bus, call, SOON_MS * 5);
    if (!begun) return false;
    dbus_message_unref(begun);
    while (dbus_connection_read_write(s->bus, -1)) {
        for (DBusMessage *m; (m = dbus_connection_pop_message(s->bus)); dbus_message_unref(m)) {
            if (!dbus_message_is_signal(m, INTERFACE "Prompt", "Completed") || !dbus_message_has_path(m, prompt)) continue;
            dbus_bool_t dismissed = TRUE;
            DBusMessageIter at;
            if (dbus_message_iter_init(m, &at) && dbus_message_iter_get_arg_type(&at) == DBUS_TYPE_BOOLEAN) dbus_message_iter_get_basic(&at, &dismissed);
            dbus_message_unref(m);
            return !dismissed;
        }
    }
    return false;
}

// The prompt that ends an answer, which every call that may need the person has.
static bool ask_after(Store *s, DBusMessage *answer) {
    DBusMessageIter at;
    const char *prompt = "/";
    if (!answer || !dbus_message_iter_init(answer, &at)) return false;
    do {
        if (dbus_message_iter_get_arg_type(&at) == DBUS_TYPE_OBJECT_PATH) dbus_message_iter_get_basic(&at, &prompt);
    } while (dbus_message_iter_next(&at));
    return ask(s, strcmp(prompt, "/") == 0 ? NULL : prompt);
}

static bool unlock(Store *s, const char *path) {
    DBusMessage *call = desk_method(SERVICE, ROOT, INTERFACE "Service", "Unlock");
    if (call) dbus_message_append_args(call, DBUS_TYPE_ARRAY, DBUS_TYPE_OBJECT_PATH, &(const char **){ &path }, 1, DBUS_TYPE_INVALID);
    DBusMessage *answer = desk_call(s->bus, call, SOON_MS * 5);
    bool ok = ask_after(s, answer);
    if (answer) dbus_message_unref(answer);
    return ok;
}

static void append_names(Store *s, DBusMessageIter *at) {
    DBusMessageIter names, entry;
    const char *pairs[2][2] = { { "service", s->service_name }, { "account", s->account } };
    dbus_message_iter_open_container(at, DBUS_TYPE_ARRAY, "{ss}", &names);
    for (int i = 0; i < 2; i++) {
        dbus_message_iter_open_container(&names, DBUS_TYPE_DICT_ENTRY, NULL, &entry);
        desk_append_text(&entry, pairs[i][0]);
        desk_append_text(&entry, pairs[i][1]);
        dbus_message_iter_close_container(&names, &entry);
    }
    dbus_message_iter_close_container(at, &names);
}

// The secret with the store's names, open to read. *out is a path to free.
static int32_t find_item(Store *s, char **out) {
    DBusMessage *call = desk_method(SERVICE, ROOT, INTERFACE "Service", "SearchItems");
    if (call) {
        DBusMessageIter at;
        dbus_message_iter_init_append(call, &at);
        append_names(s, &at);
    }
    DBusMessage *answer = desk_call(s->bus, call, SOON_MS * 5);
    if (!answer) return BLOOD_UI_CRED_ERR_FAILED;
    *out = path_in(answer);
    dbus_message_unref(answer);
    if (!*out) return BLOOD_UI_CRED_ERR_NOT_FOUND;
    if (unlock(s, *out)) return BLOOD_UI_CRED_OK;
    free(*out);
    *out = NULL;
    return BLOOD_UI_CRED_ERR_ACCESS_DENIED;
}

int32_t blood_ui_desktop_cred_get(
    const uint8_t *svc, uint64_t svc_len, const uint8_t *acct, uint64_t acct_len, uint8_t *out, uint64_t out_cap, uint64_t *out_len
) {
    *out_len = 0;
    Store s;
    char *item = NULL;
    int32_t answer = open_store(&s, svc, svc_len, acct, acct_len);
    if (answer == BLOOD_UI_CRED_OK) answer = find_item(&s, &item);
    if (answer == BLOOD_UI_CRED_OK) {
        DBusMessage *call = desk_method(SERVICE, item, INTERFACE "Item", "GetSecret");
        if (call) dbus_message_append_args(call, DBUS_TYPE_OBJECT_PATH, &s.session, DBUS_TYPE_INVALID);
        DBusMessage *got = desk_call(s.bus, call, SOON_MS * 5);
        DBusMessageIter at, secret, bytes;
        answer = BLOOD_UI_CRED_ERR_FAILED;
        // (session, parameters, value, content type)
        if (got && dbus_message_iter_init(got, &at) && dbus_message_has_signature(got, "(oayays)")) {
            const uint8_t *value = NULL;
            int len = 0;
            dbus_message_iter_recurse(&at, &secret);
            dbus_message_iter_next(&secret);
            dbus_message_iter_next(&secret);
            dbus_message_iter_recurse(&secret, &bytes);
            dbus_message_iter_get_fixed_array(&bytes, &value, &len);
            *out_len = (uint64_t)len;
            if (!out || (uint64_t)len > out_cap) answer = BLOOD_UI_CRED_ERR_BUFFER_TOO_SMALL;
            else if (len > 0) {
                memcpy(out, value, (size_t)len);
                answer = BLOOD_UI_CRED_OK;
            }
        }
        if (got) dbus_message_unref(got);
    }
    free(item);
    close_store(&s);
    return answer;
}

// A computer where nothing was ever kept has no store to put a secret in: this makes one, and the person chooses its password.
static bool make_default_collection(Store *s) {
    DBusMessage *call = desk_method(SERVICE, ROOT, INTERFACE "Service", "CreateCollection");
    if (call) {
        DBusMessageIter at, options;
        dbus_message_iter_init_append(call, &at);
        desk_open_options(&at, &options);
        desk_option_text(&options, INTERFACE "Collection.Label", "Login");
        dbus_message_iter_close_container(&at, &options);
        desk_append_text(&at, "default");
    }
    DBusMessage *answer = desk_call(s->bus, call, SOON_MS * 5);
    bool ok = ask_after(s, answer);
    if (answer) dbus_message_unref(answer);
    return ok;
}

static bool has_default_collection(Store *s) {
    DBusMessage *call = desk_method(SERVICE, ROOT, INTERFACE "Service", "ReadAlias");
    if (call) dbus_message_append_args(call, DBUS_TYPE_STRING, &(const char *){ "default" }, DBUS_TYPE_INVALID);
    DBusMessage *answer = desk_call(s->bus, call, SOON_MS * 5);
    char *path = path_in(answer);
    if (answer) dbus_message_unref(answer);
    free(path);
    return path != NULL;
}

int32_t blood_ui_desktop_cred_set(
    const uint8_t *svc, uint64_t svc_len, const uint8_t *acct, uint64_t acct_len, const uint8_t *secret, uint64_t secret_len
) {
    if (!secret || secret_len == 0u || secret_len > BLOOD_UI_CRED_MAX_SECRET_BYTES) return BLOOD_UI_CRED_ERR_INVALID_SECRET;
    Store s;
    int32_t answer = open_store(&s, svc, svc_len, acct, acct_len);
    if (answer == BLOOD_UI_CRED_OK && !has_default_collection(&s) && !make_default_collection(&s)) answer = BLOOD_UI_CRED_ERR_ACCESS_DENIED;
    if (answer == BLOOD_UI_CRED_OK && !unlock(&s, DEFAULT)) answer = BLOOD_UI_CRED_ERR_ACCESS_DENIED;
    DBusMessage *call = answer == BLOOD_UI_CRED_OK ? desk_method(SERVICE, DEFAULT, INTERFACE "Collection", "CreateItem") : NULL;
    if (call) {
        DBusMessageIter at, options, entry, value, whole, bytes;
        dbus_bool_t replaces = TRUE;
        const uint8_t *none = secret;
        dbus_message_iter_init_append(call, &at);
        desk_open_options(&at, &options);
        desk_option_text(&options, INTERFACE "Item.Label", s.service_name);
        desk_open_option(&options, INTERFACE "Item.Attributes", "a{ss}", &entry, &value);
        append_names(&s, &value);
        desk_close_option(&options, &entry, &value);
        dbus_message_iter_close_container(&at, &options);
        dbus_message_iter_open_container(&at, DBUS_TYPE_STRUCT, NULL, &whole);
        dbus_message_iter_append_basic(&whole, DBUS_TYPE_OBJECT_PATH, &s.session);
        dbus_message_iter_open_container(&whole, DBUS_TYPE_ARRAY, "y", &bytes);
        dbus_message_iter_append_fixed_array(&bytes, DBUS_TYPE_BYTE, &none, 0);
        dbus_message_iter_close_container(&whole, &bytes);
        dbus_message_iter_open_container(&whole, DBUS_TYPE_ARRAY, "y", &bytes);
        dbus_message_iter_append_fixed_array(&bytes, DBUS_TYPE_BYTE, &secret, (int)secret_len);
        dbus_message_iter_close_container(&whole, &bytes);
        desk_append_text(&whole, "application/octet-stream");
        dbus_message_iter_close_container(&at, &whole);
        dbus_message_iter_append_basic(&at, DBUS_TYPE_BOOLEAN, &replaces);
        DBusMessage *made = desk_call(s.bus, call, SOON_MS * 5);
        if (!made) answer = BLOOD_UI_CRED_ERR_FAILED;
        else if (!ask_after(&s, made)) answer = BLOOD_UI_CRED_ERR_ACCESS_DENIED;
        if (made) dbus_message_unref(made);
    }
    close_store(&s);
    return answer;
}

int32_t blood_ui_desktop_cred_delete(const uint8_t *svc, uint64_t svc_len, const uint8_t *acct, uint64_t acct_len) {
    Store s;
    char *item = NULL;
    int32_t answer = open_store(&s, svc, svc_len, acct, acct_len);
    if (answer == BLOOD_UI_CRED_OK) answer = find_item(&s, &item);
    if (answer == BLOOD_UI_CRED_OK) {
        DBusMessage *gone = desk_call(s.bus, desk_method(SERVICE, item, INTERFACE "Item", "Delete"), SOON_MS * 5);
        answer = !gone ? BLOOD_UI_CRED_ERR_FAILED : ask_after(&s, gone) ? BLOOD_UI_CRED_OK : BLOOD_UI_CRED_ERR_ACCESS_DENIED;
        if (gone) dbus_message_unref(gone);
    }
    free(item);
    close_store(&s);
    return answer;
}
