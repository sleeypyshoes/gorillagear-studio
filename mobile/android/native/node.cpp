// The node the phone app starts AnySync with: Node's own command line, and nothing else. See python.c.
namespace node { int Start(int argc, char **argv); }

int main(int argc, char **argv) { return node::Start(argc, argv); }
