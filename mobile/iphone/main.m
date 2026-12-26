// A test, not the app: can all of Studio's engines live in one iPhone program? Each runs in a thread of its own.
#import <UIKit/UIKit.h>
#import <Python/Python.h>
#import <NodeMobile/NodeMobile.h>
#include <pthread.h>

extern void StudioMain(char *);
extern void *vosk_model_new(const char *);
__attribute__((used)) static void *keep = (void *)vosk_model_new;     // or the linker leaves speech out

static NSString *code;

static void start(void *(*what)(void *)) {
    pthread_attr_t a;
    pthread_t t;
    pthread_attr_init(&a);
    pthread_attr_setstacksize(&a, 8 << 20);      // the usual half a megabyte is too little for Node and Python
    pthread_create(&t, &a, what, NULL);
}

static void *studio(void *_) {
    StudioMain("studio\n-service\n-kind\nmac\n-machine\niphone-test");
    printf("PROBE studio stopped\n");
    return NULL;
}

static void *node(void *_) {
    // node_start wants its words one after another in one piece of memory
    NSArray *words = @[ @"node", [code stringByAppendingPathComponent:@"node.js"], code ];
    size_t size = 0;
    for (NSString *w in words) size += strlen(w.UTF8String) + 1;
    char *all = calloc(size, 1), *at = all, *argv[4] = {0};
    for (int i = 0; i < 3; i++) { argv[i] = at; at = stpcpy(at, [words[i] UTF8String]) + 1; }
    printf("PROBE node stopped (%d)\n", node_start(3, argv));
    return NULL;
}

static void *python(void *_) {
    PyConfig c;
    PyConfig_InitPythonConfig(&c);
    c.install_signal_handlers = 0;
    c.buffered_stdio = 0;
    c.write_bytecode = 0;
    c.use_system_logger = 0;     // what it says goes with the rest, not to the phone's own log
    NSString *home = [NSBundle.mainBundle.resourcePath stringByAppendingPathComponent:@"python"];
    PyConfig_SetBytesString(&c, &c.home, home.UTF8String);
    char *argv[] = { "python3", strdup([code stringByAppendingPathComponent:@"all_in_one.py"].UTF8String), strdup(code.UTF8String) };
    PyConfig_SetBytesArgv(&c, 3, argv);
    PyStatus s = Py_InitializeFromConfig(&c);
    if (PyStatus_Exception(s)) { printf("PROBE python failed: %s\n", s.err_msg); return NULL; }
    printf("PROBE python stopped (%d)\n", Py_RunMain());
    return NULL;
}

@interface App : UIResponder <UIApplicationDelegate>
@property(nonatomic, strong) UIWindow *window;
@end
@implementation App
- (BOOL)application:(UIApplication *)a didFinishLaunchingWithOptions:(NSDictionary *)o {
    setvbuf(stdout, NULL, _IONBF, 0);
    code = [NSBundle.mainBundle.resourcePath stringByAppendingPathComponent:@"code"];
    NSString *home = [NSSearchPathForDirectoriesInDomains(NSDocumentDirectory, NSUserDomainMask, YES) firstObject];
    NSString *models = [code stringByAppendingPathComponent:@"models"];
    setenv("HOME", home.UTF8String, 1);
    setenv("GORILLAGEAR_STUDIO_DIR", [home stringByAppendingPathComponent:@"studio"].UTF8String, 1);
    setenv("PIPROMPTER_HOME", [home stringByAppendingPathComponent:@"PiPrompter"].UTF8String, 1);
    setenv("AUTOCUE_MODELS", models.UTF8String, 1);
    setenv("PROBE_MODEL", [models stringByAppendingPathComponent:[NSFileManager.defaultManager contentsOfDirectoryAtPath:models error:nil].firstObject].UTF8String, 1);
    start(studio);
    start(node);
    start(python);
    return YES;
}
@end

int main(int argc, char *argv[]) {
    @autoreleasepool { return UIApplicationMain(argc, argv, nil, @"App"); }
}
