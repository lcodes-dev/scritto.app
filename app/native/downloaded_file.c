// Marks a file as downloaded, as browsers do, so that macOS checks it (Gatekeeper) before it is opened for the first time.
#include <stddef.h>
#include <stdint.h>

#ifdef __APPLE__
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/xattr.h>
#include <time.h>

void scritto_file_mark_downloaded(const uint8_t *path, size_t length) {
    char *name = malloc(length + 1);
    if (!name) return;
    memcpy(name, path, length);
    name[length] = 0;
    // The flags of a download, when it was saved, and by which app.
    char mark[64];
    snprintf(mark, sizeof mark, "0081;%08lx;Scritto;", (unsigned long)time(NULL));
    // A file that has the mark keeps it: the person may have allowed it to open.
    setxattr(name, "com.apple.quarantine", mark, strlen(mark), 0, XATTR_CREATE);
    free(name);
}
#else
void scritto_file_mark_downloaded(const uint8_t *path, size_t length) {
    (void)path;
    (void)length;
}
#endif
