# Architecture

## The idea in one paragraph

A failed system call leaves two traces: an error number returned to the program, and often a line of text the program prints about it. `howcome` sees both as they happen. It keeps the recent failed calls of every process, reads what each process prints, and when a printed line names an error it looks for the call that produced it. While that process is still stopped, it looks up the facts around the failure. When the command ends unsuccessfully, it picks the failure that explains the end.

## Processes

```
howcome (front)  ──▶  howcome (tracer)  ──▶  the command and its children
   waits, exits           ptrace                    traced
```

- **The front** is what the shell sees. It forwards signals, prints the report and returns the exit status.
- **The tracer** starts the command, follows it and writes the report, which it hands to the front: by then the terminal belongs to the caller again.
- They are separate because of background processes. The command runs with a seccomp filter that tells the kernel to stop at certain calls and ask the tracer. Such a filter cannot be removed, and without a tracer the kernel makes those calls fail. If a command leaves a daemon behind, the tracer has to stay for it, while the shell must get its prompt back. So the front leaves and the tracer remains until the last traced process ends.

If the tracer dies, the kernel kills the traced processes (`PTRACE_O_EXITKILL`). A dead command is better than one whose system calls fail for no visible reason.

## Packages

| Package | Responsibility | Knows about |
|---|---|---|
| `main` | Options, the front process, exit status | tracer, report |
| `internal/tracer` | ptrace and seccomp. Turns stops into events: process started, program started, call failed, text printed, about to exit, killed | Linux only |
| `internal/diagnose` | Keeps the recent past of each process, matches text to calls, chooses what to report | events, explain |
| `internal/explain` | Given one failed call and a stopped process, looks up the facts and writes the sentence | `/proc`, `/sys`, the file system; read-only |
| `internal/report` | Text and JSON output, cleaning of untrusted text | findings |

`tracer` does not know what an error means. `explain` does not know why it was asked. `diagnose` connects them, and is where every judgement about relevance is made, so that it can be read and tested in one place.

## The tracer

- **Only some calls are watched.** Calls that take a path or an address, start processes, create sockets, take locks or map memory. Frequent ones that rarely matter (`read`, `write`, `futex`, `poll`) run at full speed. `write` is watched only where it reaches the terminal or the standard streams.
- **`PTRACE_GET_SYSCALL_INFO`** (Linux 5.3) returns the call number, arguments and result in the same form on every architecture. The only architecture-specific parts are the table of call numbers and one register write.
- **Arguments are read only after a failure**, when the caller's memory still holds them. Successful calls cost two stops and no copying.
- **`CLONE_UNTRACED` is removed** from `clone` calls. A child started with it would escape the tracer but keep the filter, and its system calls would fail. strace had the same bug ([#303](https://github.com/strace/strace/issues/303)).

## Matching

A printed line can be tied to a failed call in two ways:

1. **By error.** The line contains the text of an error (`Permission denied`), its symbol (`EACCES`) or its number (`os error 13`), and the process had a call fail with that error just before.
2. **By name.** The line contains the file name or the port of a call that failed just before.

If several calls fit, one whose path appears in the line wins, then the most recent.

Three details matter in practice:

- Many runtimes print a line in pieces, one `write` per piece, so lines are put back together per process.
- When a program fails to start another one, the failing call is made by the short-lived child, and the message is printed by the parent. Calls made between `fork` and `exec` therefore count as the parent's too, and a new child knows what its parent has tried.
- Some facts do not last. By the time a program says "Too many open files", it may have closed them. For such errors the facts are looked up when the call fails, within a total time limit.

Writes to ordinary files are not watched. If a program reports a full disk, the file systems it is writing to are checked instead.

## Choosing

Only processes on the *failing chain* are considered: those that ended unsuccessfully and whose ancestors, up to the command itself, all did as well. A failure the parent recovered from is not on it.

When a process with unsuccessful children ends, the child that counts is the last one with the same exit status, or else the last one. If nothing was found for that child, what went wrong before it is not reported: the parent had carried on. For shells this is exact, as their status is that of the last command.

Among what remains, the strongest evidence wins, and then the most recent:

1. a process killed by a signal that is never routine: out of memory, `SIGSEGV`, `SIGBUS`, `SIGSYS` and similar
2. a printed line that states the error of a failed call, or a program that could not be started
3. a printed line that names the file of a failed call without stating the error
4. a routine signal
5. a call that failed shortly before the end, reported as `likely`
6. nothing, and the report says so

A finding from a process that ended with the same status as its parent counts one step more.

## Failure behaviour

- An error or panic while analysing is caught, noted in the report, and does not affect the command.
- Lookups that scan `/proc` have a time limit, because a process is stopped while they run.
- Everything kept per process is bounded, so a command that fails a million calls does not grow the tracer.

## Dependencies

`golang.org/x/sys/unix`, for system call numbers, constants and structures the frozen standard `syscall` package lacks. Nothing else.

## Why Go

The tool has to be copied into arbitrary containers, so it must be one static file that does not depend on the C library there. Go does this without a cross toolchain and for both architectures. It parses memory of untrusted processes, so memory safety matters. ptrace requires all calls to come from one thread, which `runtime.LockOSThread` provides; Delve has relied on this for years.
