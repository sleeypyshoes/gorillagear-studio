// Read first by each of FFmpeg's command-line files (video/build.sh), so that they can be run more than once in a program that is
// not theirs: they talk to the ends they are given, and leave the program's own keyboard, signals and life alone.
#pragma once
#include <signal.h>
#include <stdio.h>
#include <stdlib.h>
#include <termios.h>
#include <unistd.h>
#include <sys/resource.h>

#include "libavformat/avformat.h"

extern FILE *inside_out, *inside_err;
void inside_wait(void);
_Noreturn void inside_exit(int code);

#undef stdout
#undef stderr
#define stdout inside_out
#define stderr inside_err
#define printf(...) fprintf(inside_out, __VA_ARGS__)
#define vprintf(f, l) vfprintf(inside_out, f, l)
#define putchar(c) fputc(c, inside_out)
#define exit(code) inside_exit(code)
#define signal(what, how) ((void)0)
#define sigaction(what, how, old) ((void)(how))
#define tcgetattr(fd, to) (-1)
#define tcsetattr(fd, when, to) ((void)0)
#define av_read_frame(from, to) (inside_wait(), av_read_frame(from, to))      // where a pause takes hold
