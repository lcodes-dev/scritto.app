// Reads text in an old encoding with the system's iconv.
#include <errno.h>
#include <iconv.h>
#include <stdint.h>
#include <string.h>

// Writes `from` as UTF-8 to `to`, which needs room for four times as many bytes and eight more. Bytes that mean nothing become U+FFFD.
// Returns the length, or -1 when the system doesn't know the encoding.
int64_t scritto_text_decode(const uint8_t *name, size_t name_length, const uint8_t *from, size_t length, uint8_t *to, size_t room) {
    char encoding[64];
    if (name_length >= sizeof encoding) return -1;
    memcpy(encoding, name, name_length);
    encoding[name_length] = 0;
    iconv_t converter = iconv_open("UTF-8", encoding);
    if (converter == (iconv_t)-1) return -1;
    char *in = (char *)from, *out = (char *)to;
    size_t in_left = length, out_left = room;
    while (in_left) {
        if (iconv(converter, &in, &in_left, &out, &out_left) != (size_t)-1) break;
        if (errno == E2BIG || out_left < 3) break;
        memcpy(out, "\xEF\xBF\xBD", 3);
        out += 3;
        out_left -= 3;
        if (errno == EINVAL) break; // It ends in the middle of a character.
        in++;
        in_left--;
    }
    iconv(converter, NULL, NULL, &out, &out_left);
    iconv_close(converter);
    return (int64_t)(room - out_left);
}
