// Only for try_it.sh. The simulator lets an app do what a real iPhone or iPad stops it for, so this has the simulator refuse too.
#include <errno.h>
#include <signal.h>
#include <sys/socket.h>
#include <sys/types.h>
#include <sys/uio.h>
#include <unistd.h>

static int no_sendfile(int f, int s, off_t at, off_t *size, struct sf_hdtr *more, int flags) {
    static const char said[] = "\nREFUSED sendfile: a real iPhone ends the app here\n";
    write(2, said, sizeof said - 1);
    signal(SIGSYS, SIG_DFL);
    kill(getpid(), SIGSYS);
    errno = ENOSYS;
    return -1;
}

static pid_t no_fork(void) {
    errno = EPERM;
    return -1;
}

#define INSTEAD(mine, theirs) \
    __attribute__((used, section("__DATA,__interpose"))) static const struct { const void *a, *b; } mine##_for_##theirs = { (const void *)mine, (const void *)theirs };
INSTEAD(no_sendfile, sendfile)
INSTEAD(no_fork, fork)
