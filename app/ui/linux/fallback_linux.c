// See fallback_linux.h.
#define _POSIX_C_SOURCE 200809L
#include "fallback_linux.h"
#if UI_LINUX_HAS_TEXT
#include "../ui_ime.h"
#include <math.h>
#include <pthread.h>
#include <stdio.h>
#include <string.h>
#include <fontconfig/fontconfig.h>
#include FT_TRUETYPE_TABLES_H
#include FT_TRUETYPE_TAGS_H

#define PATH_CAP   1024u
#define ANSWER_CAP 4096u
_Static_assert((ANSWER_CAP & (ANSWER_CAP - 1u)) == 0u, "ANSWER_CAP must be a power of two");

typedef struct {
    char       path[PATH_CAP];
    int        index;
    FcCharSet *chars;
    bool       bold;
    bool       emoji;
} FallbackFont;

typedef struct {
    uint32_t key; // the scalar, twice, plus one for bold; 0 is an empty place, as no font is asked for NUL
    int      font;
} Answer;

static pthread_mutex_t g_mu = PTHREAD_MUTEX_INITIALIZER;
// Fonts are only ever added, so a font's number and path stay good without the lock.
static FallbackFont    g_fonts[UI_FALLBACK_CAP];
static uint32_t        g_font_count;
static Answer          g_answers[ANSWER_CAP];
static int             g_emoji = UI_OWN_FONT;
static bool            g_emoji_looked;

static int add_font(const char *path, int index, FcCharSet *chars, bool bold, bool emoji) {
    if (g_font_count == UI_FALLBACK_CAP || strlen(path) >= PATH_CAP) return UI_OWN_FONT;
    FallbackFont *f = &g_fonts[g_font_count];
    snprintf(f->path, sizeof(f->path), "%s", path);
    f->index = index;
    f->chars = FcCharSetCopy(chars);
    f->bold = bold;
    f->emoji = emoji;
    return (int)g_font_count++;
}

static int add_pattern(FcPattern *p, bool bold, bool emoji) {
    FcChar8 *path = NULL;
    FcCharSet *chars = NULL;
    int index = 0;
    if (FcPatternGetString(p, FC_FILE, 0, &path) != FcResultMatch || FcPatternGetCharSet(p, FC_CHARSET, 0, &chars) != FcResultMatch) {
        return UI_OWN_FONT;
    }
    if (FcPatternGetInteger(p, FC_INDEX, 0, &index) != FcResultMatch) index = 0;
    return add_font((const char *)path, index, chars, bold, emoji);
}

// The font Fontconfig prefers for a letter: of 'family', or of any when none of that has it.
static int find_font(const char *family, uint32_t scalar, bool bold) {
    FcPattern *want = FcPatternCreate();
    FcCharSet *chars = FcCharSetCreate();
    int font = UI_OWN_FONT;
    if (want && chars && FcCharSetAddChar(chars, scalar)) {
        FcPatternAddString(want, FC_FAMILY, (const FcChar8 *)family);
        FcPatternAddInteger(want, FC_WEIGHT, bold ? FC_WEIGHT_BOLD : FC_WEIGHT_REGULAR);
        FcPatternAddCharSet(want, FC_CHARSET, chars);
        FcPatternAddBool(want, FC_COLOR, FcFalse);
        FcConfigSubstitute(NULL, want, FcMatchPattern);
        FcDefaultSubstitute(want);
        FcResult res = FcResultNoMatch;
        FcPattern *found = FcFontMatch(NULL, want, &res);
        FcCharSet *has = NULL;
        if (found && FcPatternGetCharSet(found, FC_CHARSET, 0, &has) == FcResultMatch && FcCharSetHasChar(has, scalar)) {
            font = add_pattern(found, bold, false);
        }
        if (found) FcPatternDestroy(found);
    }
    if (chars) FcCharSetDestroy(chars);
    if (want) FcPatternDestroy(want);
    return font;
}

// The font for a letter the run's own font lacks.
static int font_for(uint32_t scalar, bool bold) {
    if (scalar == 0u) return UI_OWN_FONT;
    uint32_t key = scalar * 2u + (bold ? 1u : 0u);
    Answer *answer = &g_answers[(key * 2654435761u) >> 20u & (ANSWER_CAP - 1u)];
    if (answer->key == key) return answer->font;
    int font = UI_OWN_FONT;
    for (uint32_t i = 0; i < g_font_count && font == UI_OWN_FONT; i++) {
        if (!g_fonts[i].emoji && g_fonts[i].bold == bold && FcCharSetHasChar(g_fonts[i].chars, scalar)) font = (int)i;
    }
    // DejaVu Sans is where Blood looks for signs such as arrows and ticks.
    if (font == UI_OWN_FONT) font = find_font("DejaVu Sans", scalar, bold);
    *answer = (Answer){ .key = key, .font = font };
    return font;
}

// Whether FreeType can draw a font's colours itself: pictures, or layers of version 0. Version 1 has gradients.
static bool draws_colors(const char *path, int index) {
    FT_Library ft = NULL;
    FT_Face face = NULL;
    if (FT_Init_FreeType(&ft) != 0) return false;
    bool ok = false;
    if (FT_New_Face(ft, path, index, &face) == 0) {
        FT_Byte version[2] = { 0xFFu, 0xFFu };
        FT_ULong size = sizeof(version);
        ok = FT_HAS_COLOR(face) &&
             (FT_HAS_FIXED_SIZES(face) || (FT_Load_Sfnt_Table(face, TTAG_COLR, 0, version, &size) == 0 && version[0] == 0u && version[1] == 0u));
        FT_Done_Face(face);
    }
    FT_Done_FreeType(ft);
    return ok;
}

static int emoji_font(void) {
    if (g_emoji_looked) return g_emoji;
    g_emoji_looked = true;
    FcPattern *want = FcPatternCreate();
    FcObjectSet *fields = FcObjectSetBuild(FC_FILE, FC_INDEX, FC_CHARSET, (char *)NULL);
    if (want && fields) {
        FcPatternAddBool(want, FC_COLOR, FcTrue);
        FcFontSet *found = FcFontList(NULL, want, fields);
        for (int i = 0; found && i < found->nfont && g_emoji == UI_OWN_FONT; i++) {
            FcChar8 *path = NULL;
            FcCharSet *chars = NULL;
            int index = 0;
            (void)FcPatternGetInteger(found->fonts[i], FC_INDEX, 0, &index);
            if (FcPatternGetString(found->fonts[i], FC_FILE, 0, &path) == FcResultMatch &&
                FcPatternGetCharSet(found->fonts[i], FC_CHARSET, 0, &chars) == FcResultMatch &&
                FcCharSetHasChar(chars, 0x1F600u) && draws_colors((const char *)path, index)) {
                g_emoji = add_font((const char *)path, index, chars, false, true);
            }
        }
        if (found) FcFontSetDestroy(found);
    }
    if (fields) FcObjectSetDestroy(fields);
    if (want) FcPatternDestroy(want);
    return g_emoji;
}

void ui_fallback_add_emoji(const char *path) {
    if (!draws_colors(path, 0)) return;
    pthread_mutex_lock(&g_mu);
    if (g_emoji == UI_OWN_FONT || strcmp(g_fonts[g_emoji].path, path) != 0) {
        int count = 0;
        FcPattern *p = FcFreeTypeQuery((const FcChar8 *)path, 0, NULL, &count);
        int font = p ? add_pattern(p, false, true) : UI_OWN_FONT;
        if (p) FcPatternDestroy(p);
        if (font != UI_OWN_FONT) {
            g_emoji = font;
            g_emoji_looked = true;
        }
    }
    pthread_mutex_unlock(&g_mu);
}

const char *ui_fallback_file(int font, int *index) {
    if (font < 0 || (uint32_t)font >= UI_FALLBACK_CAP) return NULL;
    *index = g_fonts[font].index;
    return g_fonts[font].path;
}

// Unicode's signs below U+1F000 that are emoji without being asked (Emoji_Presentation).
static bool is_emoji_by_itself(uint32_t c) {
    static const uint16_t ranges[][2] = {
        { 0x231A, 0x231B }, { 0x23E9, 0x23EC }, { 0x23F0, 0x23F0 }, { 0x23F3, 0x23F3 }, { 0x25FD, 0x25FE }, { 0x2614, 0x2615 },
        { 0x2648, 0x2653 }, { 0x267F, 0x267F }, { 0x2693, 0x2693 }, { 0x26A1, 0x26A1 }, { 0x26AA, 0x26AB }, { 0x26BD, 0x26BE },
        { 0x26C4, 0x26C5 }, { 0x26CE, 0x26CE }, { 0x26D4, 0x26D4 }, { 0x26EA, 0x26EA }, { 0x26F2, 0x26F3 }, { 0x26F5, 0x26F5 },
        { 0x26FA, 0x26FA }, { 0x26FD, 0x26FD }, { 0x2705, 0x2705 }, { 0x270A, 0x270B }, { 0x2728, 0x2728 }, { 0x274C, 0x274C },
        { 0x274E, 0x274E }, { 0x2753, 0x2755 }, { 0x2757, 0x2757 }, { 0x2795, 0x2797 }, { 0x27B0, 0x27B0 }, { 0x27BF, 0x27BF },
        { 0x2B1B, 0x2B1C }, { 0x2B50, 0x2B50 }, { 0x2B55, 0x2B55 },
    };
    if (c >= 0x1F000u) return c < 0x20000u;
    for (size_t i = 0; i < sizeof(ranges) / sizeof(ranges[0]); i++) {
        if (c >= ranges[i][0] && c <= ranges[i][1]) return true;
    }
    return false;
}

static uint32_t next_at(const uint8_t *s, uint32_t len, uint32_t at) {
    at++;
    while (at < len && (s[at] & 0xC0u) == 0x80u) at++;
    return at;
}

static uint32_t scalar_at(const uint8_t *s, uint32_t len, uint32_t at) {
    return at < len ? ui_utf8_scalar_at(s, len, at) : 0u;
}

#define KEYCAP       0x20E3u
#define JOINER       0x200Du
#define AS_TEXT      0xFE0Eu
#define AS_EMOJI     0xFE0Fu

// Where the emoji that starts at 'at' ends, or 'at' when there is none: a sign with its skin colour, a key, a flag, or
// several joined into one.
static uint32_t emoji_end(const uint8_t *s, uint32_t len, uint32_t at) {
    uint32_t c = scalar_at(s, len, at);
    uint32_t end = next_at(s, len, at);
    uint32_t after = scalar_at(s, len, end);
    if (after == AS_TEXT || !(is_emoji_by_itself(c) || after == AS_EMOJI)) return at;
    bool is_flag = c >= 0x1F1E6u && c <= 0x1F1FFu;
    if (is_flag && after >= 0x1F1E6u && after <= 0x1F1FFu) return next_at(s, len, end);
    while (end < len) {
        c = scalar_at(s, len, end);
        if (c == JOINER && next_at(s, len, end) < len) end = next_at(s, len, next_at(s, len, end));
        else if (c == AS_EMOJI || c == KEYCAP || (c >= 0x1F3FBu && c <= 0x1F3FFu) || (c >= 0xE0020u && c <= 0xE007Fu)) end = next_at(s, len, end);
        else break;
    }
    return end;
}

// Marks and signs without a shape of their own, which stay with what is before them.
static bool belongs_to_before(uint32_t c) {
    return (c >= 0x0300u && c <= 0x036Fu) || (c >= 0x200Bu && c <= 0x200Fu) || (c >= 0x202Au && c <= 0x202Eu) ||
           (c >= 0x2060u && c <= 0x206Fu) || (c >= 0xFE00u && c <= 0xFE0Fu) || c == 0xFEFFu || c == 0x00ADu ||
           (c >= 0xE0000u && c <= 0xE0FFFu);
}

static bool is_bold(FT_Face face) {
    const TT_OS2 *os2 = (const TT_OS2 *)FT_Get_Sfnt_Table(face, FT_SFNT_OS2);
    return os2 && os2->version != 0xFFFFu ? os2->usWeightClass >= 600u : (face->style_flags & FT_STYLE_FLAG_BOLD) != 0;
}

static int letter_font(FT_Face own, uint32_t c) {
    if (c < 0x20u || FT_Get_Char_Index(own, c) != 0u) return UI_OWN_FONT;
    return font_for(c, is_bold(own));
}

// The font of what is at 'at', and in *end where that ends.
static int font_at(FT_Face own, const uint8_t *s, uint32_t len, uint32_t at, uint32_t *end) {
    *end = emoji_end(s, len, at);
    if (*end > at && emoji_font() != UI_OWN_FONT && FcCharSetHasChar(g_fonts[g_emoji].chars, scalar_at(s, len, at))) return g_emoji;
    *end = next_at(s, len, at);
    return letter_font(own, scalar_at(s, len, at));
}

UiTextPiece ui_text_piece(FT_Face own, const uint8_t *s, uint32_t len, uint32_t from) {
    uint32_t ascii = from;
    while (ascii < len && s[ascii] < 0x80u) ascii++;
    if (ascii == len) return (UiTextPiece){ .from = from, .to = len, .font = UI_OWN_FONT };
    pthread_mutex_lock(&g_mu);
    uint32_t to = from;
    int font = font_at(own, s, len, from, &to);
    while (to < len) {
        uint32_t c = scalar_at(s, len, to), end = to;
        if (belongs_to_before(c)) {
            to = next_at(s, len, to);
            continue;
        }
        if (font_at(own, s, len, to, &end) == font) {
            to = end;
            continue;
        }
        // The spaces between words of another script stay in its piece: words written from the right keep their order.
        uint32_t word = to;
        while (word < len && s[word] == ' ') word++;
        if (font == UI_OWN_FONT || word == to || word == len || font_at(own, s, len, word, &end) != font ||
            !FcCharSetHasChar(g_fonts[font].chars, ' ') || g_fonts[font].emoji) break;
        to = end;
    }
    pthread_mutex_unlock(&g_mu);
    return (UiTextPiece){ .from = from, .to = to, .font = font };
}

FT_Face ui_open_face(FT_Library ft, const char *path, int index, uint32_t px_q4, float *zoom) {
    FT_Face face = NULL;
    *zoom = 1.0f;
    if (FT_New_Face(ft, path, index, &face) != 0) return NULL;
    if (FT_Set_Char_Size(face, 0, (FT_F26Dot6)(px_q4 * 16u), 72, 72) == 0) return face;
    float want = (float)px_q4 * 0.25f;
    int best = -1;
    for (int i = 0; i < face->num_fixed_sizes; i++) {
        float size = (float)face->available_sizes[i].y_ppem / 64.0f;
        if (size > 0.0f && (best < 0 || fabsf(size - want) < fabsf((float)face->available_sizes[best].y_ppem / 64.0f - want))) best = i;
    }
    if (best < 0 || FT_Select_Size(face, best) != 0) {
        FT_Done_Face(face);
        return NULL;
    }
    *zoom = want * 64.0f / (float)face->available_sizes[best].y_ppem;
    return face;
}
#endif
