// See transfer_linux.h.
#include "transfer_linux.h"
#include <stdlib.h>
#include <string.h>

static TransferPart g_staged[TRANSFER_PARTS], g_offered[TRANSFER_PARTS];
static uint32_t     g_staged_count, g_offered_count;
Drag g_drag;

bool transfer_stage(const uint8_t *type, size_t type_len, const uint8_t *data, size_t len) {
    if (type_len == 0u || type_len >= TRANSFER_TYPE_CAP || len == 0u || len > TRANSFER_MAX || g_staged_count == TRANSFER_PARTS) return false;
    TransferPart p = { .data = malloc(len), .len = len };
    if (!p.data) return false;
    memcpy(p.type, type, type_len);
    memcpy(p.data, data, len);
    g_staged[g_staged_count++] = p;
    return true;
}

void transfer_offer_staged(void) {
    for (uint32_t i = 0; i < g_offered_count; i++) free(g_offered[i].data);
    memcpy(g_offered, g_staged, sizeof(g_offered));
    g_offered_count = g_staged_count;
    g_staged_count = 0u;
}

uint32_t transfer_offered(const TransferPart **out) {
    *out = g_offered;
    return g_offered_count;
}

const TransferPart *transfer_part(const char *type) {
    for (uint32_t i = 0; i < g_offered_count; i++) if (strcmp(g_offered[i].type, type) == 0) return &g_offered[i];
    return NULL;
}

uint8_t *transfer_copy(const char *type, size_t *out_len) {
    const TransferPart *p = transfer_part(type);
    uint8_t *copy = p ? malloc(p->len) : NULL;
    if (copy) memcpy(copy, p->data, *out_len = p->len);
    return copy;
}

void transfer_drag_over(const void *window, float x, float y) {
    if (g_drag.stage != DRAG_DROPPED) g_drag = (Drag){ .stage = DRAG_OVER, .window = window, .x = x, .y = y };
}

void transfer_drag_leave(const void *window) {
    if (g_drag.stage == DRAG_OVER && g_drag.window == window) g_drag = (Drag){ 0 };
}

void transfer_drop(uint8_t *uris, size_t len) {
    if (g_drag.stage != DRAG_OVER || !uris) {
        free(uris);
        if (g_drag.stage == DRAG_OVER) g_drag = (Drag){ 0 };
        return;
    }
    g_drag.stage = DRAG_DROPPED;
    g_drag.uris = uris;
    g_drag.len = len;
}
