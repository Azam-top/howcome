# The problem and the evidence for it

## The problem

When a system call fails, Linux returns a number. `13` becomes "Permission denied". The number has no room for *which file*, *which directory on the way to it*, *which port*, *which limit*, or *which other process*. Programs often print the text of that number and nothing else:

```
Error: Permission denied (os error 13)
```

The developer now has to rediscover something the kernel knew a moment ago.

A second form is a message that is misleading: `No such file or directory` for a script that plainly exists (its interpreter does not), or `No space left on device` when the disk is half empty (the inotify watch limit was reached). A third is no message at all: `Killed`.

## Evidence

| Claim | Evidence | Strength |
|---|---|---|
| It happens in widely used tools | Threads in deno, cargo, rust-analyzer, codex, flow and just, listed in [SOURCES.md](SOURCES.md) | Strong: independent projects, primary threads |
| Maintainers cannot tell from the report and ask for strace | deno#7085: "Getting an strace of this might help us debug." GitHub search finds about 5,900 issues with "run strace" in a comment | Strong for the pattern; the count is approximate |
| strace is the known answer but a poor fit | zed#14222: "Running with strace produces a 18MB logfile!" | One clear example, plus the design of strace itself: it reports every call, not the one that mattered |
| It will not be fixed at the source, at least in Rust | Three Rust internals threads from 2017 to 2025; the objection is the cost of an allocation in every error | Strong: stated by people who work on std |
| Developers pay to avoid it | `fs-err`, 184M downloads, exists to put the path back into Rust I/O errors | Strong that the need exists; downloads do not count people |
| People search for it, repeatedly, for years | 22 Stack Overflow questions with 13.6M views in total | Moderate: views are not people, and some of these messages do include a file name |

GitHub titles containing "os error 2" number about 2,400, and "os error 13" about 640. The match is loose (it also catches "OS Error: … errno = 2" from Flutter), so these are orders of magnitude only.

## What the evidence does not show

- How often a typical developer hits this in a week. Nothing found measures that.
- That people would install a tool for it. `thefuck` (98k stars) shows that a "run this after a failure" command can become popular, but it solves a different problem.
- That the problem is as common in Python, Node or Go. Those runtimes usually include the path. The gain there is smaller: *why* a named path was refused, not *which* path.

## Who has the problem

Developers and operators who build, test or run software on Linux, including containers, CI and WSL 2, when a command fails and the message is not enough. A second group is maintainers of command-line tools, who receive such messages in bug reports and need one more fact from the reporter's machine.

## Answers to the product questions

1. **What are they trying to do?** Get a failing command to work, or get a usable bug report.
2. **How often?** Irregularly. This is a tool for the moment of being stuck, like strace, not a daily one.
3. **What do they use now?** Search engines, an AI assistant that sees only the same incomplete text, or strace if they know it.
4. **What is solved well?** Recording system calls (strace); checking permissions on a path you already know (`namei -l`, `whycant`, `denied`); post-mortem crash analysis (gdb, rr).
5. **What is still painful?** Finding *the one* failed call that matters among thousands, in the right process of a tree, and then looking up the surrounding facts.
6. **Why have existing tools not solved it?** strace is a recorder and deliberately does not judge. libexplain explains well, but the program has to be linked against it, or the user must retype the failed call by hand.
7. **What would make someone switch?** Nothing to learn: put one word in front of the command.
8. **What would make a maintainer trust it?** It must not change the outcome of the command, must say when it does not know, and must not leak secrets into a pasted report.
9. **What could prevent adoption?** Wrong answers; breaking the traced program; being unknown at the moment of need; Linux only.
