# Sources

All sources were read on **2026-12-24**. Numbers are as returned on that date.

How the research was done:

- GitHub search, REST and GraphQL APIs through `gh`; Stack Exchange API; Hacker News Algolia API; web search; direct page fetches.
- Selected repositories were shallow-cloned and their source read. The "Read" column in the repository tables says how deep each one went: *source*, *README*, *issues*, or only *metadata*.
- Reddit's JSON API returned HTTP 403, so **no Reddit thread was read**. Nothing in this directory relies on Reddit.
- GitHub search counts are approximate and include noise (bots, unrelated matches). They are used as rough signals, never as proof.

"Primary" below means the source itself is the thing being claimed (an issue thread, source code, an API number). "Anecdotal" means one person's report or opinion.

## Issue threads where the error message left out the cause

| Source | Published | Kind | What it shows |
|---|---|---|---|
| [denoland/deno#7085](https://github.com/denoland/deno/issues/7085) "deno upgrade error: No such file or directory (os error 2)" | 2020-08-17 | Primary | The error names no file. A maintainer replies: "Getting an strace of this might help us debug." 24 comments. |
| [zed-industries/zed#14222](https://github.com/zed-industries/zed/issues/14222) "Zed is slow to start on linux" | 2024-07-11 | Primary | A maintainer asks for `strace -ftT`; the user answers "Running with strace produces a 18MB logfile!" Shows that raw strace output is hard to pass around. (The bug itself was slowness, not a failure.) |
| [openai/codex#49731](https://github.com/openai/codex/issues/49731) "Failed to create unified exec process: No such file or directory" | 2026-09-30 | Primary | 47 comments; users attach `strace -f -e trace=execve` to find which path was missing. |
| [rust-lang/cargo#6757](https://github.com/rust-lang/cargo/issues/6757) "Permission denied (os error 13) when cargo build" | 2019-03-16 | Primary | 45 comments on an error that does not say what was denied. |
| [rust-lang/rust-analyzer#2653](https://github.com/rust-lang/rust-analyzer/issues/2653) "cargo metadata failed: Permission denied (os error 13)" | 2019-12-23 | Primary | Same pattern in an editor integration; 21 comments. |
| [casey/just#2719](https://github.com/casey/just/issues/2719) "Recipe with shebang … Permission denied (os error 13)" | 2025-04-23 | Primary | The message names a directory but not the reason. |
| [meta/flow#7509](https://github.com/facebook/flow/issues/7509) "Not working in node:alpine" | 2019-02-26 | Primary | `spawn …/flow ENOENT` for a binary that exists; the ELF interpreter was missing. |
| [moby/buildkit#2567](https://github.com/moby/buildkit/issues/2567), [#2039](https://github.com/moby/buildkit/issues/2039) | 2022-01-19, 2021-03-24 | Primary | Evidence for a rejected candidate (cache-miss explanations). |
| [astral-sh/uv#11525](https://github.com/astral-sh/uv/issues/11525) "git bisect like feature for updating lock files" | 2025-02-14, closed 2026-09-23 | Primary | Closed with "There does not seem to be enough interest in this". Evidence *against* a rejected candidate. |

## Language communities

| Source | Published | Kind | What it shows |
|---|---|---|---|
| [Rust internals: "Add filename information to io::Error"](https://internals.rust-lang.org/t/add-filename-information-to-io-error/5120) | 2017-04-19 | Primary (design discussion) | The request is old. "Adding the information to io::Error fixes the problem in one place for everyone." |
| [Rust internals: "NotFound error message: add filename"](https://internals.rust-lang.org/t/std-notfound-error-message-add-filename/22941) | 2025-05-19 | Primary | Why it is not added: carrying the path costs an allocation. |
| [Rust internals: "Inherited C-badness in std::io::Error"](https://internals.rust-lang.org/t/inherited-c-badness-in-std-error/23792) | 2025-12-03 | Primary for the design position, anecdotal for the cost | 55 posts. One author: "I have probably wasted weeks" on parameterless errors "across all languages". |
| [Rust users: "Locating source of IO error in my code"](https://users.rust-lang.org/t/locating-source-of-io-error-in-my-code/134821) | 2025-10-20 | Anecdotal | A backtrace did not reveal the file; the advice given was `strace`. |
| [crates.io: `fs-err`](https://crates.io/crates/fs-err) "drop-in replacement for std::fs with more helpful error messages" | updated 2026-12-22 | Primary | 184,207,346 downloads, 47,818,247 in the last 90 days. The crate's purpose is to add the missing path. Downloads are mostly transitive and CI traffic, so they show breadth, not users. |
| [Peter Miller, "No Medium Found: when it's time to read strerror" (LCA 2010), shipped as `explain_lca2010(1)`](https://dyn.manpages.debian.org/buster/explain/explain_lca2010.1) | 2010 | Primary | The case for detailed explanations, by the author of libexplain. Notes that support staff use strace but "this avenue is not open when reading bug reports". |

## Stack Overflow

Questions about failures whose message leaves out the cause or the fix. Views accumulate over years and include repeat visits; they show that people keep landing here, not how many people have the problem.

| Question | Asked | Score | Views |
|---|---|---:|---:|
| [What killed my process and why?](https://stackoverflow.com/questions/726690) | 2009-04-07 | 835 | 671,949 |
| [Kubernetes Pods Terminated - Exit Code 137](https://stackoverflow.com/questions/59729917) | 2020-01-14 | 43 | 217,872 |
| [Process finished with exit code 137 in PyCharm](https://stackoverflow.com/questions/43268156) | 2017-04-07 | 124 | 222,681 |
| [React Native Error: ENOSPC: System limit for number of file watchers reached](https://stackoverflow.com/questions/55763428) | 2019-04-19 | 655 | 660,058 |
| [Nodemon Error: "System limit for number of file watchers reached"](https://stackoverflow.com/questions/53930305) | 2018-12-26 | 299 | 355,292 |
| [Bash script – "/bin/bash^M: bad interpreter: No such file or directory"](https://stackoverflow.com/questions/14219092) | 2013-01-08 | 875 | 1,397,921 |
| [./configure : /bin/sh^M : bad interpreter](https://stackoverflow.com/questions/2920416) | 2010-05-27 | 453 | 613,008 |
| [Linux error while loading shared libraries: cannot open shared object file: No such file or directory](https://stackoverflow.com/questions/480764) | 2009-01-26 | 614 | 2,220,324 |
| [python: error while loading shared libraries: libpython3.4m.so.1.0: cannot open shared object file: No such file or directory](https://stackoverflow.com/questions/43333207) | 2017-04-10 | 78 | 262,647 |
| [node and Error: EMFILE, too many open files](https://stackoverflow.com/questions/8965606) | 2012-01-22 | 284 | 444,207 |
| [Error: EMFILE: too many open files - React Native CLI](https://stackoverflow.com/questions/58675179) | 2019-11-02 | 186 | 222,502 |
| [standard_init_linux.go:178: exec user process caused "exec format error"](https://stackoverflow.com/questions/42494853) | 2017-02-27 | 353 | 423,359 |
| [Docker : exec /usr/bin/sh: exec format error](https://stackoverflow.com/questions/73285601) | 2022-08-09 | 204 | 408,470 |
| [Docker complains about "no space left on device", how to clean up?](https://stackoverflow.com/questions/30604846) | 2015-06-02 | 763 | 770,872 |
| [Node / Express: EADDRINUSE, Address already in use - how can I stop the process using the port?](https://stackoverflow.com/questions/4075287) | 2010-11-02 | 925 | 1,837,717 |
| [nginx - nginx: [emerg] bind() to [::]:80 failed (98: Address already in use)](https://stackoverflow.com/questions/14972792) | 2013-02-20 | 416 | 659,740 |
| [What generates the "text file busy" message in Unix?](https://stackoverflow.com/questions/16764946) | 2013-05-27 | 231 | 377,797 |
| [Argument list too long error for rm, cp, mv commands](https://stackoverflow.com/questions/11289551) | 2012-07-02 | 913 | 1,018,812 |
| [What can cause a “Resource temporarily unavailable” on sock send() command](https://stackoverflow.com/questions/14370489) | 2013-01-17 | 109 | 341,873 |
| [fork: retry: Resource temporarily unavailable](https://stackoverflow.com/questions/12079087) | 2012-08-22 | 82 | 201,446 |
| [OSError: [Errno 18] Invalid cross-device link](https://stackoverflow.com/questions/42392600) | 2017-02-22 | 132 | 142,638 |
| [Python subprocess.Popen "OSError: [Errno 12] Cannot allocate memory"](https://stackoverflow.com/questions/1367373) | 2009-09-02 | 135 | 181,793 |
| **Total (22 questions)** | | | **13,652,978** |
A keyword search for time- and timezone-dependent test failures, one of the rejected candidates, returned few relevant questions with low scores.

## Hacker News

| Source | Published | What it shows |
|---|---|---|
| [The Magic of strace](https://news.ycombinator.com/item?id=7155799) (531 points) | 2014-01-31 | Lasting interest in strace as a way to get at hidden causes |
| [Why strace doesn't work in Docker](https://news.ycombinator.com/item?id=23065994) (329 points) | 2020-05-04 | ptrace inside containers matters to people |
| [Strace – My Favourite Secret Weapon](https://news.ycombinator.com/item?id=16353054) (311 points) | 2018-02-11 | "Secret weapon" is the point: experts know it, others do not |

Searches for comments about error messages lacking file names returned nothing useful.

## Data analysed for rejected candidates

- **nixpkgs** snapshot `c0d74c66ba0d` (2026-12-23), 41,458 package files. Counted comments near test overrides by category: network 1,419 files; flaky or timing 439; `HOME` 114 (and 1,581 files give the build a writable `HOME`); locale 40; timezone 33; date or time 23; CPU count 21; directory order 0. A sample showed roughly a third to a half of the "date/time" matches were false. Primary data, but only for what breaks in the Nix sandbox today.
- **CI jobs that shift the clock by hand**: [django-ca](https://github.com/mathiasertl/django-ca/blob/main/.github/workflows/faketime.yml), [sbom-tools](https://github.com/sbom-tool/sbom-tools/blob/main/.github/workflows/faketime.yml), [Mindwtr](https://github.com/dongdongbh/Mindwtr/blob/main/.github/workflows/clock-shift.yml).

## Maintainer workload and AI-generated contributions

- [Help Net Security on a Linux Foundation survey](https://helpnetsecurity.com/2026/10/26/linux-foundation-open-source-ai-slop), 2026-10-26, and [InfoQ, "AI floods close projects"](https://infoq.com/news/2026/02/ai-floods-close-projects), 2026-02. Read as search excerpts only, not in full. Used to rule out products that generate more issues or pull requests.

## Program terms

- [Claude for Open Source](https://claude.com/contact-sales/claude-for-oss) and its [terms](https://www.anthropic.com/claude-for-oss-terms), fetched in full. See the assessment in the final report.

## Tracer behaviour

- [strace#303](https://github.com/strace/strace/issues/303) and [#426](https://github.com/strace/strace/pull/426): children cloned with `CLONE_UNTRACED` escape the tracer but keep its seccomp filter.
- [strace#433](https://github.com/strace/strace/issues/433): `PTRACE_LISTEN` can fail with `EIO` when a multi-threaded process gets a stop signal.
- [strace#126](https://github.com/strace/strace/issues/126): `no_new_privs` breaks `sudo` under a seccomp-filtered tracer.
- strace(1), section on `--seccomp-bpf`.

## Repositories

### Tracing and failure diagnosis

| Repository | Stars | Open issues | Last push | License | Read |
|---|---:|---:|---|---|---|
| [nvbn/thefuck](https://github.com/nvbn/thefuck) | 98347 | 320 | 2024-07-19 | MIT | metadata |
| [iovisor/bcc](https://github.com/iovisor/bcc) | 22792 | 890 | 2026-12-10 | Apache-2.0 | metadata |
| [rr-debugger/rr](https://github.com/rr-debugger/rr) | 10801 | 458 | 2026-12-21 | other | metadata |
| [bpftrace/bpftrace](https://github.com/bpftrace/bpftrace) | 10480 | 169 | 2026-12-23 | Apache-2.0 | metadata |
| [draios/sysdig](https://github.com/draios/sysdig) | 8323 | 108 | 2026-04-13 | other | metadata |
| [inspektor-gadget/inspektor-gadget](https://github.com/inspektor-gadget/inspektor-gadget) | 2998 | 311 | 2026-12-23 | Apache-2.0 | metadata |
| [strace/strace](https://github.com/strace/strace) | 2745 | 83 | 2026-12-23 | other | man page, issues |
| [andrewrk/poop](https://github.com/andrewrk/poop) | 2059 | 19 | 2026-05-04 | MIT | metadata |
| [facebookexperimental/hermit](https://github.com/facebookexperimental/hermit) | 1446 | 52 | 2026-12-23 | other | metadata |
| [shobrook/wut](https://github.com/shobrook/wut) | 1423 | 12 | 2024-12-20 | MIT | metadata |
| [JakWai01/lurk](https://github.com/JakWai01/lurk) | 1162 | 16 | 2026-04-20 | Apache-2.0 | README, issues |
| [spieglt/whatfiles](https://github.com/spieglt/whatfiles) | 951 | 0 | 2026-09-17 | GPL-3.0 | metadata |
| [kxxt/tracexec](https://github.com/kxxt/tracexec) | 450 | 19 | 2026-12-21 | GPL-2.0 | issues |
| [brunnojob/cifuse](https://github.com/brunnojob/cifuse) | 449 | 5 | 2026-12-20 | MIT | metadata |
| [brunnojob/devrescue](https://github.com/brunnojob/devrescue) | 338 | 0 | 2026-12-20 | MIT | metadata |
| [andrewhickman/fs-err](https://github.com/andrewhickman/fs-err) | 179 | 9 | 2026-12-22 | Apache-2.0 | metadata |
| [Nudin/hstrace](https://github.com/Nudin/hstrace) | 11 | 0 | 2021-11-15 | MPL-2.0 | metadata |
| [IotaBread/wdmcf](https://github.com/IotaBread/wdmcf) | 6 | 0 | 2021-05-14 | MIT | metadata |
| [omaressamii/oomwhy](https://github.com/omaressamii/oomwhy) | 3 | 0 | 2026-12-13 | MIT | README |
| [sniarchos/why](https://github.com/sniarchos/why) | 2 | 0 | 2018-07-08 | GPL-3.0 | metadata |
| [DawnMagnet/libcheck](https://github.com/DawnMagnet/libcheck) | 0 | 0 | 2026-10-23 | MIT | README |
| [cocoa-xu/lddcheck](https://github.com/cocoa-xu/lddcheck) | 0 | 0 | 2024-01-30 | Apache-2.0 | README |
| [Juanbanpar/denywhy](https://github.com/Juanbanpar/denywhy) | 0 | 0 | 2026-10-11 | Apache-2.0 | README, tracer source |
| [zxan/mortem](https://github.com/zxan/mortem) | 0 | 0 | 2026-12-23 | none | README, analyzer source |
| [DavidVentura/strace_wrapper](https://github.com/DavidVentura/strace_wrapper) | 0 | 0 | 2018-07-19 | none | metadata |

### Environment managers

| Repository | Stars | Open issues | Last push | License | Read |
|---|---:|---:|---|---|---|
| [jdx/mise](https://github.com/jdx/mise) | 37342 | 5 | 2026-12-23 | MIT | `doctor` docs |
| [asdf-vm/asdf](https://github.com/asdf-vm/asdf) | 25685 | 131 | 2026-12-23 | MIT | metadata |
| [NixOS/nix](https://github.com/NixOS/nix) | 18230 | 2465 | 2026-12-23 | LGPL-2.1 | metadata |
| [direnv/direnv](https://github.com/direnv/direnv) | 15662 | 314 | 2026-12-14 | MIT | metadata |
| [jetify-com/devbox](https://github.com/jetify-com/devbox) | 12541 | 419 | 2026-12-23 | Apache-2.0 | metadata |
| [cachix/devenv](https://github.com/cachix/devenv) | 7907 | 343 | 2026-12-23 | Apache-2.0 | metadata |
| [devcontainers/cli](https://github.com/devcontainers/cli) | 3071 | 249 | 2026-12-17 | MIT | metadata |

### GitHub Actions / CI

| Repository | Stars | Open issues | Last push | License | Read |
|---|---:|---:|---|---|---|
| [nektos/act](https://github.com/nektos/act) | 72997 | 177 | 2026-12-21 | MIT | metadata |
| [zizmorcore/zizmor](https://github.com/zizmorcore/zizmor) | 7380 | 147 | 2026-12-23 | MIT | metadata |
| [rhysd/actionlint](https://github.com/rhysd/actionlint) | 4505 | 156 | 2026-07-16 | MIT | metadata |
| [bahdotsh/wrkflw](https://github.com/bahdotsh/wrkflw) | 3371 | 1 | 2026-11-26 | MIT | metadata |
| [github/gh-actions-lock](https://github.com/github/gh-actions-lock) | 451 | 38 | 2026-12-23 | MIT | metadata |
| [vlsi/github-actions-random-matrix](https://github.com/vlsi/github-actions-random-matrix) | 13 | 0 | 2026-08-30 | Apache-2.0 | metadata |

### Dependencies

| Repository | Stars | Open issues | Last push | License | Read |
|---|---:|---:|---|---|---|
| [renovatebot/renovate](https://github.com/renovatebot/renovate) | 23629 | 1019 | 2026-12-23 | AGPL-3.0 | metadata |
| [ossf/scorecard](https://github.com/ossf/scorecard) | 5959 | 276 | 2026-12-22 | Apache-2.0 | metadata |
| [dependabot/dependabot-core](https://github.com/dependabot/dependabot-core) | 5918 | 1295 | 2026-12-23 | MIT | metadata |
| [EmbarkStudios/cargo-deny](https://github.com/EmbarkStudios/cargo-deny) | 2541 | 88 | 2026-12-08 | Apache-2.0 | metadata |
| [osprey-oss/deptry](https://github.com/osprey-oss/deptry) | 1523 | 48 | 2026-12-23 | MIT | metadata |
| [lirantal/lockfile-lint](https://github.com/lirantal/lockfile-lint) | 873 | 5 | 2026-11-25 | Apache-2.0 | metadata |
| [google/deps.dev](https://github.com/google/deps.dev) | 473 | 66 | 2026-12-15 | Apache-2.0 | metadata |
| [SocketDev/socket-cli](https://github.com/SocketDev/socket-cli) | 353 | 2 | 2026-12-23 | other | metadata |
| [tweag/FawltyDeps](https://github.com/tweag/FawltyDeps) | 291 | 85 | 2025-07-01 | other | metadata |
| [git-pkgs/git-pkgs](https://github.com/git-pkgs/git-pkgs) | 209 | 17 | 2026-12-23 | MIT | metadata |
| [LilVi02/depsect](https://github.com/LilVi02/depsect) | 2 | 0 | 2026-09-27 | Apache-2.0 | README |
| [devel0mer/whichdep](https://github.com/devel0mer/whichdep) | 1 | 0 | 2026-11-24 | other | metadata |
| [BenMalaga/lockbisect](https://github.com/BenMalaga/lockbisect) | 0 | 0 | 2026-07-05 | MIT | metadata |

### Hooks, test runners, builds

| Repository | Stars | Open issues | Last push | License | Read |
|---|---:|---:|---|---|---|
| [expo/expo](https://github.com/expo/expo) | 54268 | 394 | 2026-12-23 | MIT | metadata |
| [bazelbuild/bazel](https://github.com/bazelbuild/bazel) | 26235 | 1614 | 2026-12-23 | Apache-2.0 | metadata |
| [pre-commit/pre-commit](https://github.com/pre-commit/pre-commit) | 15747 | 17 | 2026-12-22 | MIT | metadata |
| [earthly/earthly](https://github.com/earthly/earthly) | 12054 | 694 | 2026-10-26 | MPL-2.0 | metadata |
| [moby/buildkit](https://github.com/moby/buildkit) | 10499 | 767 | 2026-12-22 | Apache-2.0 | issue threads |
| [j178/prek](https://github.com/j178/prek) | 8989 | 18 | 2026-12-23 | MIT | metadata |
| [Kitware/CMake](https://github.com/Kitware/CMake) | 8195 | 0 | 2026-12-23 | BSD-3-Clause | metadata |
| [tox-dev/tox](https://github.com/tox-dev/tox) | 3992 | 2 | 2026-12-23 | MIT | metadata |
| [wntrblm/nox](https://github.com/wntrblm/nox) | 1574 | 56 | 2026-12-23 | Apache-2.0 | metadata |
| [omerozkilic/cacheblame](https://github.com/omerozkilic/cacheblame) | 0 | 0 | 2026-12-20 | Apache-2.0 | README |
| [allaboutaryan/whycache](https://github.com/allaboutaryan/whycache) | 0 | 0 | 2026-08-30 | MIT | metadata |

### Code and test verification

| Repository | Stars | Open issues | Last push | License | Read |
|---|---:|---:|---|---|---|
| [koalaman/shellcheck](https://github.com/koalaman/shellcheck) | 40553 | 1029 | 2026-12-09 | GPL-3.0 | metadata |
| [reviewdog/reviewdog](https://github.com/reviewdog/reviewdog) | 9828 | 118 | 2026-12-23 | MIT | metadata |
| [stryker-mutator/stryker-js](https://github.com/stryker-mutator/stryker-js) | 3536 | 91 | 2026-12-23 | Apache-2.0 | metadata |
| [sourcefrog/cargo-mutants](https://github.com/sourcefrog/cargo-mutants) | 1452 | 105 | 2026-12-22 | MIT | metadata |
| [Bachmann1234/diff_cover](https://github.com/Bachmann1234/diff_cover) | 862 | 51 | 2026-12-06 | Apache-2.0 | metadata |
| [bhaskargurram-ai/proofcheck](https://github.com/bhaskargurram-ai/proofcheck) | 1 | 0 | 2026-11-10 | MIT | metadata |
| [anatolykoptev/oxred](https://github.com/anatolykoptev/oxred) | 0 | 43 | 2026-12-16 | Apache-2.0 | README |
| [tripleWhammy/patch-evidence](https://github.com/tripleWhammy/patch-evidence) | 0 | 0 | 2026-12-17 | Apache-2.0 | metadata |

### Time and determinism

| Repository | Stars | Open issues | Last push | License | Read |
|---|---:|---:|---|---|---|
| [chaos-mesh/chaos-mesh](https://github.com/chaos-mesh/chaos-mesh) | 8023 | 329 | 2026-12-23 | Apache-2.0 | metadata |
| [wolfcw/libfaketime](https://github.com/wolfcw/libfaketime) | 3143 | 7 | 2026-12-23 | GPL-2.0 | README, issues |
| [fzakaria/rewindvm](https://github.com/fzakaria/rewindvm) | 334 | 0 | 2026-12-18 | MIT | metadata |
| [noesis-bot/clockprobe](https://github.com/noesis-bot/clockprobe) | 0 | 1 | 2026-11-08 | Apache-2.0 | source |
| [xmapst/watchmaker](https://github.com/xmapst/watchmaker) | 0 | 0 | 2026-12-08 | Apache-2.0 | README |

### Maintainer productivity

| Repository | Stars | Open issues | Last push | License | Read |
|---|---:|---:|---|---|---|
| [MunGell/awesome-for-beginners](https://github.com/MunGell/awesome-for-beginners) | 92783 | 22 | 2026-12-13 | none | metadata |
| [github/github-mcp-server](https://github.com/github/github-mcp-server) | 35504 | 275 | 2026-12-23 | MIT | metadata |
| [all-contributors/allcontributors.org](https://github.com/all-contributors/allcontributors.org) | 8137 | 79 | 2026-12-21 | MIT | metadata |
| [github/gh-aw](https://github.com/github/gh-aw) | 5887 | 473 | 2026-12-23 | MIT | metadata |
| [mitchellh/vouch](https://github.com/mitchellh/vouch) | 5252 | 16 | 2026-10-11 | MIT | metadata |
| [DeepSourceCorp/good-first-issue](https://github.com/DeepSourceCorp/good-first-issue) | 3627 | 15 | 2026-03-02 | MIT | metadata |
| [actions/stale](https://github.com/actions/stale) | 1746 | 57 | 2026-12-17 | MIT | metadata |

### Issue threads read

| Repository | Stars | Open issues | Last push | License | Read |
|---|---:|---:|---|---|---|
| [denoland/deno](https://github.com/denoland/deno) | 109098 | 1425 | 2026-12-23 | MIT | issue threads |
| [zed-industries/zed](https://github.com/zed-industries/zed) | 97488 | 2031 | 2026-12-23 | other | issue threads |
| [moby/moby](https://github.com/moby/moby) | 72496 | 3344 | 2026-12-23 | Apache-2.0 | metadata |
85 repositories in the tables above, plus `redgreen-check`, `change-guard`, `inconclusive`, `whycant`, `denied`, `why` (xin0803-z), `reprotest` and `libexplain`, which are discussed in [COMPETITORS.md](COMPETITORS.md).
