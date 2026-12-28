// Which font draws what a run's own font lacks: emoji, and letters of other scripts. Shared by text_linux.c, which
// draws, and wgpu_linux.c, which measures, so that both always agree. Scritto's, not Blood's.
#pragma once
#include "ui_linux.h"
#if UI_LINUX_HAS_TEXT
#include <ft2build.h>
#include FT_FREETYPE_H

#define UI_FALLBACK_CAP 64u
#define UI_OWN_FONT     (-1)

// Bytes [from, to) of a run, all drawn with one font: UI_OWN_FONT, or a number for ui_fallback_file.
typedef struct {
    uint32_t from, to;
    int      font;
} UiTextPiece;

// The piece that starts at 'from'. 'own' is the run's font, open at any size.
UiTextPiece ui_text_piece(FT_Face own, const uint8_t *s, uint32_t len, uint32_t from);
// The file of a fallback font, which stays valid, and the face inside it.
const char *ui_fallback_file(int font, int *index);
// An app's own colour font is asked for emoji before the system's.
void        ui_fallback_add_emoji(const char *path);

// Opens a face px_q4 quarter pixels large. A font of pictures only has some sizes: it opens at the nearest one, and
// *zoom is what makes it px_q4.
FT_Face     ui_open_face(FT_Library ft, const char *path, int index, uint32_t px_q4, float *zoom);
#endif
