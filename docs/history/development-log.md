# Development log

Times are local (UTC+5). Entries are written during the work.

## 2026-12-24 00:43 – 01:20 Research and selection

**Environment.** EndeavourOS (Arch), kernel 7.3.9, x86-64, 8 cores, 31 GiB RAM, 600 GiB free. Go 1.27.5, Python 3.14, Node 26, GCC 16, Docker 29. `gh` is authenticated. Not installed: strace, shellcheck, staticcheck, golangci-lint, actionlint. Reddit's API refuses automated access.

**Done.** Scanned 85 repositories by metadata, cloned and read the closest competitors, read issue threads, Rust internals discussions and Stack Overflow data, analysed 41,458 nixpkgs package files. Recorded in `research/`.

**Decisions.**
- Began with "tests that break on a future date". Dropped it after the nixpkgs count showed how rare it is next to other problems.
- Dropped four other ideas after finding several new tools for each.
- Selected `howcome`. Reasons and scores are in `research/DECISION.md`.
- Name checked on GitHub, PyPI, npm, crates.io, AUR, Arch packages and Homebrew: no conflicting developer tool.

**Known weak points of the research.** GitHub search counts are noisy. No source measures how often a developer hits this problem.

## 2026-12-24 14:17 – 14:44 First complete version

**Done.** `explain`, `diagnose`, `report`, options, tests, evaluation, measurements, documentation, workflows.

**Mistakes the tests found, and what was done.**
- `SIGCONT` sent only to the front left the command stopped for ever. The front now passes it on.
- A word in the output of `make` was taken for a file name. A line that does not state an error now has to contain a full path or a name with a dot.
- A failure that `make` or a shell had already moved past was reported. See "Choosing" in `ARCHITECTURE.md`.
- Looking at a named pipe blocked for ever, and the traced program with it. Only regular files are opened now.
- In a user namespace, root was credited with power over files from outside.

**Decisions.**
- Writes of 8 KiB and more to standard output are not watched. A message inside such a block is missed.
- `howcome` prints its own one-line error when a command cannot be started, as `env` does, and then the report.

## 2026-12-24 Publication

**Found by the first runs on GitHub.**
- `CLONE_UNTRACED` was not removed on arm64, because the function used needs a ptrace request that arm64 kernels do not have. The tests now pass on arm64 hardware.
- The test of the out-of-memory killer makes the x86-64 runner of GitHub shut down, so it is skipped there. Tests also check now that a limit is in force before they rely on it.
- The coreutils written in Rust, which new versions of Ubuntu use, look for optional translation files, and one was named as a cause. Such files are now ignored.
- Under a limit of processes, the Go runtime of the tracer could fail to create a thread. Threads are now created before the command starts.
