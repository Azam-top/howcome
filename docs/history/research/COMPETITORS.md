# Competitors

Read on 2026-12-24. "Source read" means the claim was checked in the code, not only in the README.

## For the selected problem

| Tool | What it does well | What it leaves to the user |
|---|---|---|
| **strace** (2.7k stars on GitHub, installed everywhere) | Complete and trusted. `-f`, `-Z` (failed calls only), `--seccomp-bpf` for speed | Deciding which of thousands of failed calls matters, and in which process. It shows `EADDRINUSE` but not who has the port |
| **libexplain** (2008 to 2014, packaged in Debian as 1.4.D001) | The best explanations of errno values so far. Walks paths, names the directory, finds the process holding a file | The program must be linked with it, or you type the failed call into `explain(1)` yourself. Predates cgroups, inotify limits in dev tools, and containers as we use them |
| **denywhy** (Rust, Oct 2026) | Runs a command and explains `EACCES`, `EPERM` and `EROFS`, including ACLs, mount flags and audit records. Grades its evidence | Other errors are "recorded with raw arguments"; "Network and IPC failures have no detailed diagnosis". Lists denials, does not pick the one behind the message. Stops at every system call (source read) |
| **mortem** (Go and BPF, created Dec 2026, no license) | Crash forensics for native programs: fault address, unwinding, fd histories | Failed calls are ranked by a fixed score per call name, and the last stderr lines are shown separately without linking the two (source read). No lookup of ports, limits or permissions |
| **whycant**, **denied**, **why** (all Oct to Dec 2026) | Walk a path and say which layer refuses which user | You have to supply the path and the user, which is what the failing program did not tell you |
| **oomwhy** (Dec 2026) | Explains OOM kills from the kernel log | Needs the kernel log, which containers and CI jobs usually cannot read |
| **lurk**, **hstrace**, **tracexec**, **whatfiles** | Nicer or narrower strace-like output | Same as strace: no judgement about relevance |
| **bcc / bpftrace** tools (`opensnoop -x`, `killsnoop`, `oomkill`) | System-wide view, low overhead | Root, kernel headers or BTF, and the same relevance problem |
| **wut**, AI assistants, **cifuse**, **devrescue** | Explain text that is already in the terminal or the log | They see only that text. If the path is not in it, they can only guess |

The gap: **no tool found connects the message a program printed to the system call that caused it, across a process tree, and then looks up the missing facts.**

Several of these neighbours appeared within the last three months. That says two things: others see the same problem, and being first is worth little. Being correct is worth more.

## For the rejected directions

| Direction | Already there |
|---|---|
| A. Environment doctor | `mise doctor`, `brew doctor`, `flutter doctor`, `expo-doctor`; mise, devbox, devenv, Nix and Dev Containers avoid the problem by construction |
| B. Issue triage | GitHub Agentic Workflows (`github/gh-aw`), `actions/stale`, GitHub's MCP server |
| C. Dependency risk | OpenSSF Scorecard, deps.dev, Socket, git-pkgs, cargo-deny, Renovate, Dependabot |
| D. "Does the test fail without the fix?" | oxred, redgreen-check, proofcheck, patch-evidence, change-guard and inconclusive, all from 2026; mutation testers such as cargo-mutants and Stryker |
| F. Contributor onboarding | awesome-for-beginners, good-first-issue, all-contributors |
| Which dependency update broke the build | depsect, whichdep, lockbisect |
| Why the Docker cache missed | cacheblame, whycache; BuildKit has added cache debugging of its own |
| Tests that break on a future date | libfaketime (3.1k stars), clockprobe, reprotest for builds |
| Undeclared build inputs | Nx Cloud sandboxing (commercial) |
| Binaries needing too new a glibc | libcheck, lddcheck, auditwheel, a one-line `objdump` |
