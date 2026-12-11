package main

// turtlePrograms are the names of the programs that charm.land/turtle's
// shcoreutils runs in this process: its table of builders, and the six
// that the interpreter's own commands shadow (echo, false, printf, pwd,
// test and true). Tab completion offers them as commands.
//
// The module keeps its table to itself, so a test holds this list to the
// table of the version in use, and says when they differ.
var turtlePrograms = []string{"base32", "base64", "basename", "cat", "chgrp",
	"chmod", "chown", "cksum", "cmp", "comm", "compress", "cp", "csplit",
	"cut", "date", "dd", "diff", "dirname", "du", "echo", "env", "expand",
	"expr", "false", "find", "fold", "grep", "gunzip", "gzcat", "gzip",
	"head", "id", "install", "join", "link", "ln", "logname", "ls", "md5sum",
	"mkdir", "mktemp", "mv", "nice", "nl", "nohup", "nproc", "od", "paste",
	"patch", "pr", "printenv", "printf", "pwd", "readlink", "realpath", "rm",
	"rmdir", "sed", "seq", "sha1sum", "sha224sum", "sha256sum", "sha384sum",
	"sha512sum", "shasum", "shuf", "sleep", "sort", "split", "stat",
	"strings", "sync", "tac", "tail", "tar", "tee", "test", "time",
	"timeout", "touch", "tr", "true", "truncate", "uname", "uncompress",
	"unexpand", "uniq", "unlink", "uudecode", "uuencode", "wc", "which",
	"whoami", "xargs", "yes", "zcat"}
