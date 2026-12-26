// What stands in for starting FFmpeg as a program, which an iPhone app can't do. Python calls video_start (video.py), and Node
// the two functions at the end (video.js).
#include <dlfcn.h>
#include <errno.h>
#include <pthread.h>
#include <signal.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <fcntl.h>
#include <node_api.h>

#define COPIES 4        // so many at once, the rest wait their turn. One is kept for ffprobe, which is over in a moment
#define SEEN __attribute__((visibility("default")))

struct run {
    struct run *next;
    int id, count, ends[4], told;       // told: the last thing it was told, or -1
    void (*tell)(int);
    char **words;
};

static pthread_mutex_t lock = PTHREAD_MUTEX_INITIALIZER;
static pthread_cond_t room = PTHREAD_COND_INITIALIZER;
static struct run *runs;
static int last, busy[COPIES];

static void path_of(int copy, char *to, size_t size) {
    Dl_info me;
    dladdr((void *)path_of, &me);
    int folder = (int)(strrchr(me.dli_fname, '/') - me.dli_fname);
#ifdef __APPLE__
    snprintf(to, size, "%.*s/../Video%d.framework/Video%d", folder, me.dli_fname, copy, copy);
#else
    snprintf(to, size, "%.*s/video%d.so", folder, me.dli_fname, copy);
#endif
}

static int ending(const struct run *r) { return r->told == 0 || r->told == 3; }

static int free_copy(const struct run *r) {
    int keep = strcmp(r->words[0], "ffprobe") ? 1 : 0, found = -1, spare = 0;
    for (int i = 0; i < COPIES; i++) if (!busy[i]) { found = i; spare++; }
    return spare > keep ? found : -1;
}

static int run_in(int copy, struct run *r) {
    char path[1024];
    path_of(copy, path, sizeof path);
    void *lib = dlopen(path, RTLD_NOW | RTLD_LOCAL);
    if (!lib) { dprintf(r->ends[2], "%s\n", dlerror()); return 127; }
    int (*go)(int, char **, int, int, int) = dlsym(lib, "inside_run");
    void (*tell)(int) = dlsym(lib, "inside_tell");
    int *used = dlsym(lib, "inside_used");
    if (*used) { dprintf(r->ends[2], "FFmpeg wasn't loaded afresh\n"); return 126; }
    *used = 1;
    pthread_mutex_lock(&lock);
    r->tell = tell;
    if (r->told >= 0) tell(r->told);
    pthread_mutex_unlock(&lock);
    int code = go(r->count, r->words, r->ends[0], r->ends[1], r->ends[2]);
    pthread_mutex_lock(&lock);
    r->tell = NULL;
    pthread_mutex_unlock(&lock);
    dlclose(lib);
    return code;
}

static void *work(void *p) {
    struct run *r = p;
    int copy = -1, code = 255;
    pthread_mutex_lock(&lock);
    while (!ending(r) && (copy = free_copy(r)) < 0) pthread_cond_wait(&room, &lock);
    if (copy >= 0) busy[copy] = 1;
    pthread_mutex_unlock(&lock);
    if (copy >= 0) code = run_in(copy, r);
    pthread_mutex_lock(&lock);
    if (copy >= 0) busy[copy] = 0;
    for (struct run **at = &runs; *at; at = &(*at)->next) if (*at == r) { *at = r->next; break; }
    pthread_cond_broadcast(&room);
    pthread_mutex_unlock(&lock);
    for (int i = 0; i < 3; i++) close(r->ends[i]);
    dprintf(r->ends[3], "%d", code);
    close(r->ends[3]);
    for (int i = 0; i < r->count; i++) free(r->words[i]);
    free(r->words);
    free(r);
    return NULL;
}

/// Starts ffmpeg or ffprobe, whichever words[0] is. Copies the ends it is given: its input, its output, its messages, and where
/// to write how it ended. An end of -1 is nowhere. Gives its number, or -1.
SEEN int video_start(int count, const char *const *words, int in, int out, int err, int done) {
    const int given[4] = { in, out, err, done };
    struct run *r = calloc(1, sizeof *r);
    pthread_t thread;
    signal(SIGPIPE, SIG_IGN);
    r->told = -1;
    r->count = count;
    r->words = calloc(count + 1, sizeof *r->words);
    for (int i = 0; i < count; i++) r->words[i] = strdup(words[i]);
    for (int i = 0; i < 4; i++) r->ends[i] = given[i] < 0 ? open("/dev/null", O_RDWR | O_CLOEXEC) : fcntl(given[i], F_DUPFD_CLOEXEC, 3);
    pthread_mutex_lock(&lock);
    int id = r->id = ++last;
    r->next = runs;
    runs = r;
    pthread_mutex_unlock(&lock);
    if (pthread_create(&thread, NULL, work, r)) return -1;
    pthread_detach(thread);
    return id;
}

/// 0: finish up. 1: wait. 2: carry on. 3: stop at once.
SEEN void video_tell(int id, int what) {
    pthread_mutex_lock(&lock);
    for (struct run *r = runs; r; r = r->next) if (r->id == id && (r->told != 3)) {
        r->told = what;
        if (r->tell) r->tell(what);
    }
    pthread_cond_broadcast(&room);
    pthread_mutex_unlock(&lock);
}

// ------------------------------------------------------------------ for Node
static void set(napi_env env, napi_value on, const char *name, int number) {
    napi_value v;
    napi_create_int32(env, number, &v);
    napi_set_named_property(env, on, name, v);
}

/// start([words], in, out, err): which of its ends are wanted. Gives { id, in, out, err, done }, the other sides of them.
static napi_value start(napi_env env, napi_callback_info info) {
    static const char *const names[4] = { "in", "out", "err", "done" };
    napi_value a[4], out;
    size_t n = 4;
    uint32_t count = 0;
    int theirs[4] = { -1, -1, -1, -1 };
    napi_get_cb_info(env, info, &n, a, NULL, NULL);
    napi_get_array_length(env, a[0], &count);
    char **words = calloc(count + 1, sizeof *words);
    for (uint32_t i = 0; i < count; i++) {
        napi_value w;
        size_t size = 0;
        napi_get_element(env, a[0], i, &w);
        napi_get_value_string_utf8(env, w, NULL, 0, &size);
        words[i] = calloc(size + 1, 1);
        napi_get_value_string_utf8(env, w, words[i], size + 1, &size);
    }
    napi_create_object(env, &out);
    for (int i = 0; i < 4; i++) {
        bool wanted = true;
        int ends[2];
        if (i < 3) napi_get_value_bool(env, a[i + 1], &wanted);
        if (!wanted || pipe(ends)) continue;
        int ours = i ? 0 : 1;
        fcntl(ends[0], F_SETFD, FD_CLOEXEC);
        fcntl(ends[1], F_SETFD, FD_CLOEXEC);
        theirs[i] = ends[!ours];
        set(env, out, names[i], ends[ours]);
    }
    set(env, out, "id", video_start((int)count, (const char *const *)words, theirs[0], theirs[1], theirs[2], theirs[3]));
    for (int i = 0; i < 4; i++) if (theirs[i] >= 0) close(theirs[i]);
    for (uint32_t i = 0; i < count; i++) free(words[i]);
    free(words);
    return out;
}

static napi_value tell(napi_env env, napi_callback_info info) {
    napi_value a[2];
    size_t n = 2;
    int id = 0, what = 0;
    napi_get_cb_info(env, info, &n, a, NULL, NULL);
    napi_get_value_int32(env, a[0], &id);
    napi_get_value_int32(env, a[1], &what);
    video_tell(id, what);
    return NULL;
}

NAPI_MODULE_INIT() {
    napi_value f;
    napi_create_function(env, "start", NAPI_AUTO_LENGTH, start, NULL, &f);
    napi_set_named_property(env, exports, "start", f);
    napi_create_function(env, "tell", NAPI_AUTO_LENGTH, tell, NULL, &f);
    napi_set_named_property(env, exports, "tell", f);
    return exports;
}
