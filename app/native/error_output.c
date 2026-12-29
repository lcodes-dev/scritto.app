// Sends what the program writes about errors to a file. Not only Scritto writes there: so do Blood, when it stops the program
// or a signal does, the C libraries and the system.
#include <fcntl.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

// Adds to the end of the file from now on. Returns what `scritto_errors_back` needs, or -1 when the file can't be opened.
int32_t scritto_errors_to_file(const uint8_t *path, size_t length) {
    char *name = malloc(length + 1);
    if (!name) return -1;
    memcpy(name, path, length);
    name[length] = 0;
    int file = open(name, O_WRONLY | O_APPEND | O_CLOEXEC);
    free(name);
    if (file < 0) return -1;
    int before = fcntl(STDERR_FILENO, F_DUPFD_CLOEXEC, 3);
    if (before >= 0) dup2(file, STDERR_FILENO);
    close(file);
    return before;
}

void scritto_errors_back(int32_t before) {
    if (before < 0) return;
    dup2(before, STDERR_FILENO);
    close(before);
}
