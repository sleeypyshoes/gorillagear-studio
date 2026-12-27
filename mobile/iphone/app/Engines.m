#import "Engines.h"
#import <NodeMobile/NodeMobile.h>
#import <Python/Python.h>
#include <pthread.h>
#include <sys/socket.h>

extern void StudioMain(char *);
extern void *vosk_model_new(const char *);
__attribute__((used)) static void *keep = (void *)vosk_model_new;     // or the linker leaves speech out

static void *run(void *block) {
    void (^what)(void) = (__bridge_transfer void (^)(void))block;
    @autoreleasepool { what(); }
    return NULL;
}

static void start(void (^what)(void)) {
    pthread_attr_t a;
    pthread_t t;
    pthread_attr_init(&a);
    pthread_attr_setstacksize(&a, 8 << 20);      // the usual half a megabyte is too little for Node and Python
    pthread_attr_setdetachstate(&a, PTHREAD_CREATE_DETACHED);
    pthread_create(&t, &a, run, (__bridge_retained void *)[what copy]);
}

void StartStudio(NSArray<NSString *> *surroundings, NSArray<NSString *> *words) {
    NSString *all = [NSString stringWithFormat:@"%@\n\n%@", [surroundings componentsJoinedByString:@"\n"], [words componentsJoinedByString:@"\n"]];
    start(^{
        StudioMain((char *)all.UTF8String);
        NSLog(@"Studio stopped");
    });
}

void StartNode(NSArray<NSString *> *words) {
    start(^{
        // node_start wants its words one after another in one piece of memory
        size_t size = 0;
        for (NSString *w in words) size += strlen(w.UTF8String) + 1;
        char *at = calloc(size, 1), **argv = calloc(words.count + 1, sizeof(char *));
        for (NSUInteger i = 0; i < words.count; i++) { argv[i] = at; at = stpcpy(at, words[i].UTF8String) + 1; }
        NSLog(@"Node stopped (%d)", node_start((int)words.count, argv));
    });
}

void StartPython(NSString *home, NSArray<NSString *> *words) {
    start(^{
        PyConfig c;
        PyConfig_InitPythonConfig(&c);
        c.install_signal_handlers = 0;
        c.buffered_stdio = 0;
        c.write_bytecode = 0;       // the app's own folder can't be written to
        c.use_system_logger = 0;
        PyConfig_SetBytesString(&c, &c.home, home.UTF8String);
        PyConfig_SetBytesString(&c, &c.executable, NSBundle.mainBundle.executablePath.UTF8String);     // it finds its compiled modules from here
        char **argv = calloc(words.count + 1, sizeof(char *));
        for (NSUInteger i = 0; i < words.count; i++) argv[i] = strdup(words[i].UTF8String);
        PyConfig_SetBytesArgv(&c, (Py_ssize_t)words.count, argv);
        PyStatus s = Py_InitializeFromConfig(&c);
        if (PyStatus_Exception(s)) { NSLog(@"Python didn't start: %s", s.err_msg); return; }
        NSLog(@"Python stopped (%d)", Py_RunMain());
    });
}

static void (^sound)(int), (^camera)(int);

void AnswerSound(void (^answer)(int)) { sound = [answer copy]; }
void AnswerCamera(void (^answer)(int)) { camera = [answer copy]; }

/// A socket with the app at the other end, or -1.
static int door(void (^answer)(int)) {
    int ends[2], yes = 1;
    if (!answer || socketpair(AF_UNIX, SOCK_STREAM, 0, ends)) return -1;
    for (int i = 0; i < 2; i++) setsockopt(ends[i], SOL_SOCKET, SO_NOSIGPIPE, &yes, sizeof yes);
    int mine = ends[0];
    start(^{ answer(mine); });
    return ends[1];
}

/// For sounddevice.py and own_camera.py, which find them by name.
__attribute__((used, visibility("default"))) int StudioSoundDoor(void) { return door(sound); }
__attribute__((used, visibility("default"))) int StudioCameraDoor(void) { return door(camera); }
