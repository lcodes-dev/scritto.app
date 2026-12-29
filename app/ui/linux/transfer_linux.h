// Clipboard contents other than plain text, and files that are dropped on the window. Scritto's, not Blood's.
#pragma once
#include "ui_linux.h"
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#define TRANSFER_MAX        (64u * 1024u * 1024u)
#define TRANSFER_WAIT_NS    1000000000uLL // Other apps may first have to make the picture or the text.
#define TRANSFER_HARD_NS    3000000000uLL
#define TRANSFER_TYPE_CAP   64u
#define TRANSFER_PARTS      4u
#define TRANSFER_FILES      "text/uri-list"

// What this app copied besides the plain text, which the window that owns the clipboard offers with it.
typedef struct { char type[TRANSFER_TYPE_CAP]; uint8_t *data; size_t len; } TransferPart;
bool                transfer_stage(const uint8_t *type, size_t type_len, const uint8_t *data, size_t len);
void                transfer_offer_staged(void); // in place of what was offered before
uint32_t            transfer_offered(const TransferPart **out);
const TransferPart *transfer_part(const char *type);
uint8_t            *transfer_copy(const char *type, size_t *out_len); // free it

// Files that are over the window, or that were dropped on it. In points from the window's top left.
typedef enum { DRAG_NONE, DRAG_OVER, DRAG_DROPPED } DragStage;
typedef struct { DragStage stage; const void *window; float x, y; uint8_t *uris; size_t len; } Drag;
extern Drag g_drag;
void transfer_drag_over(const void *window, float x, float y);
void transfer_drag_leave(const void *window);
void transfer_drop(uint8_t *uris, size_t len); // takes 'uris'; NULL when the files couldn't be read
