// FFmpeg and ffprobe as something the app calls. FFmpeg keeps its settings in global variables and expects to be run once, so
// each run has a copy of this library to itself, freshly loaded: runner.c.
#include "inside.h"
#include <fcntl.h>
#include <pthread.h>
#include <stdatomic.h>
#include <string.h>

FILE *inside_out, *inside_err;
__attribute__((visibility("default"))) int inside_used;
static atomic_int paused, ended;
static pthread_mutex_t saying = PTHREAD_MUTEX_INITIALIZER;

void inside_wait(void) { while (paused && !ended) usleep(50000); }

#define main ffmpeg_main
#include "fftools/ffmpeg.c"
#undef main
extern int ffprobe_main(int, char **);

_Noreturn void inside_exit(int code) { pthread_exit((void *)(intptr_t)code); }

/// What FFmpeg's own log says, without colours: av_log_default_callback writes to the program's stderr, not to this run's.
static void say(void *who, int level, const char *format, va_list words) {
    static int fresh = 1;
    char line[4096];
    if (level > av_log_get_level()) return;
    pthread_mutex_lock(&saying);
    av_log_format_line2(who, level, format, words, line, sizeof line, &fresh);
    fputs(line, inside_err);
    pthread_mutex_unlock(&saying);
}

struct asked { int count; char **words; };

static void *run(void *p) {
    struct asked *a = p;
    int code = strcmp(a->words[0], "ffprobe") ? ffmpeg_main(a->count, a->words) : ffprobe_main(a->count, a->words);
    return (void *)(intptr_t)code;
}

/// Runs one of them and says how it ended, as a program would. The ends stay the caller's.
__attribute__((visibility("default"))) int inside_run(int count, char **words, int in, int out, int err) {
    char ends[3][24], **own = calloc(count + 1, sizeof *own);
    struct asked a = { count, own };
    pthread_attr_t big;
    pthread_t thread;
    void *code = (void *)1;
    snprintf(ends[0], sizeof ends[0], "pipe:%d", in);
    snprintf(ends[1], sizeof ends[1], "pipe:%d", out);
    snprintf(ends[2], sizeof ends[2], "pipe:%d", err);
    for (int i = 0; i < count; i++) {
        const char *w = words[i];
        int input = i && !strcmp(words[i - 1], "-i");
        own[i] = !i ? words[i] : !strcmp(w, "-") || !strcmp(w, "pipe:") ? ends[!input] : !strcmp(w, "pipe:0") ? ends[0]
               : !strcmp(w, "pipe:1") ? ends[1] : !strcmp(w, "pipe:2") ? ends[2] : words[i];
    }
    // Or a full pipe that nobody empties would hold it for ever, even once told to stop
    if (strcmp(words[0], "ffprobe")) fcntl(out, F_SETFL, fcntl(out, F_GETFL) | O_NONBLOCK);
    inside_out = fdopen(dup(out), "w");
    inside_err = fdopen(dup(err), "w");
    if (!inside_out || !inside_err) return 1;
    setvbuf(inside_err, NULL, _IOLBF, 4096);
    stdin_interaction = 0;
    av_log_set_callback(say);
    pthread_attr_init(&big);
    pthread_attr_setstacksize(&big, 8 << 20);
    if (!pthread_create(&thread, &big, run, &a)) pthread_join(thread, &code);
    fclose(inside_out);
    fclose(inside_err);
    free(own);
    return (int)(intptr_t)code & 255;
}

/// 0: finish up. 1: wait. 2: carry on. 3: stop at once.
__attribute__((visibility("default"))) void inside_tell(int what) {
    if (!what || what == 3) {
        ended = 1;
        received_sigterm = SIGTERM;
        received_nb_signals = what ? 2 : 1;       // a second one also ends reading and writing that is waiting for someone
    } else paused = what == 1;
}
