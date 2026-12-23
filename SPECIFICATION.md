# Specification

## Summary

| | |
|---|---|
| Name | `howcome` |
| What it is | A command you put in front of another command. If that command fails, it reports what the error message left out. |
| For | Developers running software on Linux, including containers, CI and WSL 2. Maintainers of command-line tools reading bug reports. |
| Main problem | Linux errors are bare numbers. "Permission denied" does not say what was denied. |
| Primary use | `howcome ./deploy.sh` |
| Main alternatives | `strace -f`, web search, an AI assistant that sees only the same text |
| What is different | It matches the printed message to the system call that caused it, in any process of the tree, and then looks up the facts around it |
| Installation | One static binary, or `go install` |
| Runs on | Linux 5.3 or later, x86-64 and arm64. No root, no configuration, no network |

## What the first release does

1. Runs the command unchanged: same arguments, environment, terminal, working directory, limits and exit status.
2. Records system calls that fail, in every process the command starts.
3. If the command fails, picks the failure that explains it and prints a short report on standard error.
4. Says plainly when it found no explanation.
5. Writes the same report as JSON on request.

It explains:

- missing files and directories: which part of the path is missing, dangling links, what a relative path was relative to
- refused access: which directory or file refused, to whom, and whether it was the mode bits, a read-only or `noexec` mount, a sticky directory or an immutable file
- programs that will not start: missing interpreter, Windows line endings in the `#!` line, wrong architecture, not in `PATH`
- ports and connections: who has the port, whether anything listens at the other end, sockets left behind
- limits: open files, inotify watches, processes, memory, disk space and inodes
- locks: who holds them
- processes killed by a signal: the out-of-memory killer and which limit was hit, a full `/dev/shm`, a call blocked by seccomp

## What it deliberately does not do

- **Change anything.** It prints suggestions and never runs them.
- **Guess from text.** A finding always rests on something the kernel reported. With no such fact, there is no finding.
- **Explain logic errors.** A failed assertion or a compile error is the program's own decision. `howcome` says so and stops.
- **Replace strace.** It does not log every call.
- **Attach to running processes**, debug crashes in native code, or trace a whole system.
- **Use AI or the network.**
- **Support macOS or Windows.** Both would need a different engine.

## Command line

```
howcome [options] [--] command [argument...]

  -a, --all            also list the other failures that were seen
      --json           write the report as JSON
  -o, --output FILE    write the report to FILE instead of standard error
  -h, --help
      --version
```

Options end at the first word that is not one, so the command's own options need no `--`.

### Exit status

| Status | Meaning |
|---|---|
| that of the command | The command ran and exited |
| 128 + N | The command was killed by signal N |
| 125 | `howcome` itself failed, for example because tracing is not allowed here |
| 126 | The command exists but could not be started |
| 127 | The command was not found |

These are the conventions of `env`, `timeout` and the shell.

### When a report is printed

| Outcome | Report |
|---|---|
| Exit status 0 | None, unless `--all` or `--json` is given |
| Any other status, or killed by a signal | Always, even if only to say that nothing was found |
| Interrupted with Ctrl-C or terminated | Only if something was found |

## Certainty

Every finding carries one of three labels. They describe the evidence, not a probability.

| Label | Meaning |
|---|---|
| `matched` | The program printed this error, or named this file or address, just after the call failed |
| `direct` | The kernel reported it without interpretation: a fatal signal, or a program that could not be started |
| `likely` | It failed shortly before the program gave up, but nothing ties it to what was printed |

## Compatibility promises

From version 1.0, within a major version:

- finding codes such as `port-in-use` keep their meaning and are not removed
- JSON fields are not removed or given a new type; fields may be added
- exit statuses do not change

The human-readable text may change at any time. Before 1.0 anything may change, and the changelog says what did.

## Security boundaries

- It has exactly the privileges of the user who runs it, and runs exactly the command it was given.
- It opens no network connection, reads no configuration file and writes no file except the one named by `--output`.
- A report contains process names, paths, addresses, user names and the matched line of output. It does not contain command arguments, environment variables or file contents, so that it can be pasted into a bug report. Users should still read it first.
- Text taken from the traced program is cleaned of control characters before it is printed.
- While traced, a program cannot gain privileges, so `sudo` inside the command does not work. That is a rule of Linux, and the report says so when it matters.

## Acceptance criteria

1. `howcome true` prints nothing and exits 0. For ordinary commands the output, exit status, environment and limits are the same with and without `howcome`.
2. Every failure listed above has a test that causes it for real and checks the finding.
3. On a set of real programs failing for known reasons, the reported cause is correct or absent. A wrong cause is a bug of the highest severity.
4. A command that leaves a background process behind returns immediately, and the background process keeps working.
5. An internal error in the analysis never stops the traced command.
6. Building a real C project under `howcome` succeeds, and the slowdown is measured and documented.
7. The binary runs in containers based on Alpine, Debian and an empty image.
