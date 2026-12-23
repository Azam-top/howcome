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
