# Decision

**Selected: `howcome`, a Linux command that runs another command and, if it fails, reports what the error message left out.**

Decided 2026-12-24, before any product code was written. Evidence is in [PROBLEM_EVIDENCE.md](PROBLEM_EVIDENCE.md), [COMPETITORS.md](COMPETITORS.md) and [SOURCES.md](SOURCES.md).

## Scores

1 is poor, 5 is good. For Security, 5 means low risk.

| Candidate | Demand | Different | Feasible | Adoption | Ecosystem | Maintenance | Security |
|---|---:|---:|---:|---:|---:|---:|---:|
| A. EnvDoctor | 4 | 1 | 3 | 2 | 2 | 2 | 4 |
| B. IssuePilot | 4 | 1 | 3 | 2 | 2 | 3 | 2 |
| C. DepGraph | 3 | 1 | 2 | 2 | 3 | 2 | 4 |
| D. TestProof | 4 | 2 | 4 | 3 | 3 | 3 | 3 |
| E. LogLens, as a log parser | 4 | 2 | 3 | 2 | 2 | 2 | 3 |
| F. FirstPatch | 2 | 1 | 4 | 2 | 1 | 3 | 5 |
| G. Tests that depend on date, time zone or machine | 3 | 3 | 4 | 2 | 3 | 4 | 4 |
| H. Which dependency update broke the build | 2 | 2 | 3 | 3 | 2 | 2 | 3 |
| I. Why the Docker cache missed | 3 | 2 | 3 | 3 | 2 | 3 | 4 |
| J. Undeclared build inputs | 2 | 3 | 3 | 2 | 3 | 3 | 4 |
| K. Will this binary run on an older distribution | 4 | 2 | 4 | 3 | 3 | 3 | 5 |
| **L. howcome (E, rebuilt on kernel facts)** | **4** | **4** | **4** | **4** | **3** | **4** | **4** |

## Why each score

- **A.** Setup pain is real, but every ecosystem has its own `doctor`, and mise, Nix, devbox and Dev Containers remove the need. A generic one would be a pile of per-tool rules that go stale.
- **B.** Maintainers are overloaded, but GitHub ships its own agentic triage. A tool that reads issues and holds a token is also a prompt-injection target.
- **C.** Scorecard, deps.dev, Socket and git-pkgs cover it with data a small team cannot match.
- **D.** The best of the original six on demand: reviewers constantly ask whether a test fails without the fix. But at least six tools for exactly this appeared in 2026. None has users yet, so a seventh would add noise, not clarity.
- **E.** Parsing logs can only rearrange what the log says. AI assistants already do that. The missing fact is not in the log.
- **F.** Projects are currently struggling with too many low-quality contributions, not too few contributors.
- **G.** The runner-up, and where the research started. Unrelated projects hand-write the same CI job, and libfaketime cannot reach Go or static binaries. But the nixpkgs count went against it: network and `HOME` assumptions are about fifty times more common than date, time zone or locale ones, and those two already have one-line checks. A real but rare failure makes a tool people mean to run and do not.
- **H.** uv closed the request for lack of interest. Three small tools exist.
- **I.** Real pain, two new tools, and BuildKit itself is the right place to fix it.
- **J.** Few reports found, and mostly bugs rather than missing diagnostics.
- **K.** Very common failure (about 2,500 GitHub titles with "GLIBC … not found"), but people need the *build* fixed, and `objdump` already answers the checking question.
- **L.** See below. Ecosystem is a 3 because people run it by hand; other programs would depend on it only through its JSON output or as a line in issue templates. Demand is a 4 and not a 5 because nothing found measures how often the average developer gets stuck this way.

## Why this project should exist

Linux tells a failing program a number, and many programs pass on only the text of that number. The path, the port, the limit or the other process is known to the kernel at that moment and lost a microsecond later. Experts recover it with strace by reading thousands of lines. Everyone else searches the web for "Permission denied" and finds advice about somebody else's file. The recovery can be automated without guessing: watch the failed system calls, watch what the program prints, match the two by error number, process and order, then look up the surrounding facts while the process is still there. No existing tool does this, and it needs no root, no configuration, no network and no AI.

## Why would a developer use this instead of the best existing alternative?

The best alternative is `strace -f`. For `npm run build` it prints hundreds of thousands of lines in which perhaps three thousand calls failed harmlessly. Finding the one that mattered takes experience, and even then strace says `bind(…) = -1 EADDRINUSE`, not that `node` with PID 8812 has the port. `howcome npm run build` prints a few lines: the failed call that matches the message, the process it happened in, and the fact that explains it. If it cannot tell, it says so. When the user *is* an expert who wants every call, strace remains the better tool, and the documentation says that.

## Selection gate

| Requirement | Met by |
|---|---|
| Specific user group | Developers running software on Linux, including containers, CI and WSL 2; maintainers of command-line tools reading their bug reports |
| Clear job | "This command failed and the message is not enough. Tell me the missing fact." |
| Several independent sources | Issue threads in unrelated projects, Rust internals, Stack Overflow, a 2010 conference paper |
| Identifiable gap | Matching message to system call, and looking up context, checked against the source of the closest tools |
| Credible solution | ptrace with a seccomp filter is proven by `strace --seccomp-bpf`; ptrace from Go is proven by Delve |
| Feasible first release | One workflow, one binary, read-only |
| Realistic adoption path | One word before a failing command; one line in a CI job; one line in an issue template |

## What would show this decision was wrong

- In real failures, the matched call is often not the cause. Wrong answers are worse than none.
- Tracing changes the outcome of ordinary commands.
- People who try it on their own failure learn nothing they did not know.

The first two can be tested before release. The third needs users.
