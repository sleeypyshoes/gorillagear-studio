// The python3 the phone app starts PiPrompter and Multicam with: Python's own command line, and nothing else.
// Android only lets an app run programs that came inside it, so this is packed as if it were a library.
#include <Python.h>

int main(int argc, char **argv) { return Py_BytesMain(argc, argv); }
