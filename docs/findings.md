# Finding codes

The code is the stable name of a kind of finding, in the field `finding.code` of the JSON report. The wording of reports may change; codes keep their meaning.

## Files and directories

| Code | Meaning |
|---|---|
| `not-found` | A file or directory does not exist. The report says which part of the path is missing |
| `dangling-link` | A symbolic link points to something that does not exist |
| `link-loop` | Symbolic links lead in a circle |
| `not-a-directory` | A file was used as a directory |
| `is-a-directory` | A directory was used as a file or program |
| `working-directory-deleted` | The directory the program runs in no longer exists |
| `already-exists` | The name is taken |
| `directory-not-empty` | A directory with contents cannot be removed or replaced |
| `different-filesystems` | A rename or hard link across file systems |
| `name-too-long` | A path or one part of it is too long |
| `busy` | The file or directory is in use by the system, for example as a mount point |
| `invalid-argument` | The kernel rejected the arguments of the call |
| `call-failed` | A call failed for a reason with no special explanation |

## Access

| Code | Meaning |
|---|---|
| `permission-denied` | Owner, group and mode refuse access, or something else does, which the report then says |
| `group-not-active` | The user was added to the group that has access, but has not logged in again since |
| `sticky-directory` | Only the owner may remove files in this directory |
| `protected-file` | `fs.protected_regular` refuses to open another user's file in a sticky directory |
| `immutable-file` | The file was made immutable or append-only with `chattr` |
| `read-only-filesystem` | The file system is mounted read-only |
| `noexec-mount` | The file system is mounted with `noexec` |
| `needs-privilege` | The call needs privileges the process does not have |
| `privileges-blocked` | A setuid program such as `sudo` cannot gain privileges under `howcome` |
| `already-traced` | A debugger or similar cannot work because `howcome` traces the process |

## Starting programs

| Code | Meaning |
|---|---|
| `command-not-found` | The command is in no directory of `PATH` |
| `not-in-path` | The command exists, but in a directory that is not in `PATH` |
| `not-executable` | The file has no execute permission |
| `missing-interpreter` | The interpreter in the `#!` line, or the loader of a binary, does not exist |
| `windows-line-endings` | The `#!` line ends in a carriage return |
| `wrong-architecture` | The program is for another processor or system |
| `not-a-program` | The file is neither a binary program nor a script |
| `program-being-written` | A process still has the program open for writing |
| `program-in-use` | The file cannot be written because it is a running program |
| `arguments-too-long` | Arguments and environment exceed the limit |
| `cannot-start` | Any other reason |

## Ports and connections

| Code | Meaning |
|---|---|
| `port-in-use` | A process has the port |
| `port-in-time-wait` | No process has the port, but the system still keeps it |
| `privileged-port` | Low ports are reserved |
| `address-not-local` | The address to listen on does not belong to this machine |
| `socket-exists` | The socket file is in use, or left over |
| `cannot-listen` | Any other reason for not listening |
| `nothing-listening` | No program on this machine accepts connections there |
| `connection-refused` | Another machine refused the connection |
| `connection-timeout` | Nothing answered |
| `network-unreachable` | There is no route |
| `no-local-port` | No local address or port is available for the connection |
| `connection-blocked` | This machine refused to make the connection |
| `cannot-connect` | Any other reason for not connecting |

## Limits and locks

| Code | Meaning |
|---|---|
| `too-many-open-files` | The process reached its limit of open files |
| `system-file-limit` | The system reached its limit of open files |
| `too-many-watches` | The user reached the limit of inotify watches |
| `too-many-watchers` | The user reached the limit of inotify instances |
| `too-many-processes` | The user or control group reached the limit of processes and threads |
| `cannot-fork` | Any other reason for not creating a process |
| `disk-full` | No space is left |
| `no-inodes` | There is space, but no room for more files |
| `quota-exceeded` | The disk quota is used up |
| `out-of-memory` | Memory was refused, or the out-of-memory killer ended the process |
| `cannot-lock-memory` | The limit of locked memory was reached |
| `file-size-limit` | The process may not write a file this large |
| `cpu-time-limit` | The process used up its processor time |
| `locked` | Another process holds the file lock |
| `cannot-lock` | Any other reason for not locking |

## Signals

| Code | Meaning |
|---|---|
| `invalid-memory-access` | `SIGSEGV` |
| `stack-overflow` | `SIGSEGV` just below the stack |
| `bus-error` | `SIGBUS`, cause unknown |
| `file-truncated` | `SIGBUS` because a mapped file was shortened |
| `shared-memory-full` | `SIGBUS` because `/dev/shm` is full |
| `illegal-instruction` | `SIGILL` |
| `arithmetic-error` | `SIGFPE` |
| `blocked-by-seccomp` | `SIGSYS` |
| `aborted` | `SIGABRT` |
| `broken-pipe` | `SIGPIPE` |
| `killed` | `SIGKILL`, not for lack of memory |
| `killed-by-signal` | Any other signal |
