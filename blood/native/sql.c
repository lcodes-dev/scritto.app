// The few SQLite calls Scritto needs, in a form that is safe to call from Blood: every text and blob is copied, so
// neither side keeps an address of the other's memory. Handles are numbers, 0 when there is none.
#include "sqlite3.h"
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

static sqlite3 *database(uint64_t handle) { return (sqlite3 *)(uintptr_t)handle; }
static sqlite3_stmt *statement(uint64_t handle) { return (sqlite3_stmt *)(uintptr_t)handle; }

// Opens a file, which may be new. Also returns a handle when it fails, for the message; close it too.
uint64_t scritto_sql_open(const uint8_t *path, size_t length) {
    char *name = malloc(length + 1);
    if (!name) return 0;
    memcpy(name, path, length);
    name[length] = 0;
    sqlite3 *opened = NULL;
    int flags = SQLITE_OPEN_READWRITE | SQLITE_OPEN_CREATE | SQLITE_OPEN_FULLMUTEX | SQLITE_OPEN_EXRESCODE;
    sqlite3_open_v2(name, &opened, flags, NULL);
    free(name);
    return (uint64_t)(uintptr_t)opened;
}

void scritto_sql_close(uint64_t handle) { sqlite3_close_v2(database(handle)); }

int32_t scritto_sql_error_code(uint64_t handle) { return handle ? sqlite3_extended_errcode(database(handle)) : SQLITE_NOMEM; }

// One task at a time uses the connection. The lock counts, so the same thread may take it again.
void scritto_sql_lock(uint64_t handle) { sqlite3_mutex_enter(sqlite3_db_mutex(database(handle))); }
void scritto_sql_unlock(uint64_t handle) { sqlite3_mutex_leave(sqlite3_db_mutex(database(handle))); }

int32_t scritto_sql_is_in_transaction(uint64_t handle) { return !sqlite3_get_autocommit(database(handle)); }
int64_t scritto_sql_changes(uint64_t handle) { return sqlite3_changes64(database(handle)); }

// Copies as much of a text as fits and returns its whole length.
static uint64_t copy_out(const void *from, uint64_t length, uint8_t *to, size_t room) {
    if (from && length && room) memcpy(to, from, length < room ? length : room);
    return from ? length : 0;
}

uint64_t scritto_sql_error_text(uint64_t handle, uint8_t *to, size_t room) {
    const char *text = handle ? sqlite3_errmsg(database(handle)) : "out of memory";
    return copy_out(text, strlen(text), to, room);
}

// Prepares the statement that starts at `from`. `next` becomes where the following one starts. Returns 0 on an error,
// and also for a rest with only spaces and comments, when the error code is 0.
uint64_t scritto_sql_prepare(uint64_t handle, const uint8_t *sql, size_t length, uint64_t from, uint64_t *next) {
    sqlite3_stmt *prepared = NULL;
    const char *start = (const char *)sql + from, *tail = start;
    if (length - from > INT32_MAX) return 0;
    sqlite3_prepare_v2(database(handle), start, (int)(length - from), &prepared, &tail);
    *next = from + (uint64_t)(tail - start);
    return (uint64_t)(uintptr_t)prepared;
}

int32_t scritto_sql_parameters(uint64_t s) { return sqlite3_bind_parameter_count(statement(s)); }
int32_t scritto_sql_bind_null(uint64_t s, int32_t at) { return sqlite3_bind_null(statement(s), at); }
int32_t scritto_sql_bind_int(uint64_t s, int32_t at, int64_t value) { return sqlite3_bind_int64(statement(s), at, value); }
int32_t scritto_sql_bind_real(uint64_t s, int32_t at, double value) { return sqlite3_bind_double(statement(s), at, value); }
int32_t scritto_sql_bind_text(uint64_t s, int32_t at, const uint8_t *text, size_t length) {
    return sqlite3_bind_text64(statement(s), at, length ? (const char *)text : "", length, SQLITE_TRANSIENT, SQLITE_UTF8);
}
int32_t scritto_sql_bind_blob(uint64_t s, int32_t at, const uint8_t *bytes, size_t length) {
    return sqlite3_bind_blob64(statement(s), at, length ? (const void *)bytes : "", length, SQLITE_TRANSIENT);
}

// 100 when there is a row, 101 when there are no more, or an error code.
int32_t scritto_sql_step(uint64_t s) { return sqlite3_step(statement(s)); }
void scritto_sql_finish(uint64_t s) { sqlite3_finalize(statement(s)); }

int32_t scritto_sql_columns(uint64_t s) { return sqlite3_column_count(statement(s)); }
// 1 whole number, 2 number, 3 text, 4 blob, 5 null.
int32_t scritto_sql_kind(uint64_t s, int32_t at) { return sqlite3_column_type(statement(s), at); }
int64_t scritto_sql_int(uint64_t s, int32_t at) { return sqlite3_column_int64(statement(s), at); }
double scritto_sql_real(uint64_t s, int32_t at) { return sqlite3_column_double(statement(s), at); }
uint64_t scritto_sql_length(uint64_t s, int32_t at) {
    sqlite3_column_blob(statement(s), at);
    return (uint64_t)sqlite3_column_bytes(statement(s), at);
}
uint64_t scritto_sql_bytes(uint64_t s, int32_t at, uint8_t *to, size_t room) {
    const void *from = sqlite3_column_blob(statement(s), at);
    return copy_out(from, (uint64_t)sqlite3_column_bytes(statement(s), at), to, room);
}
