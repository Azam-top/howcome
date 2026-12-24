# Evaluation with real programs

Done on 2026-12-24 on Arch Linux, by running each command and reading the report. The set is small and was chosen by the author, so it shows that the approach works and not how often.

| Command | Reported | Right |
|---|---|---|
| `npm start`, script reads a missing file | `not-found`, missing directory named | yes |
| `npm run` with a tool that is not installed | `command-not-found` | yes |
| `cargo run` with no toolchain configured | nothing | yes, the program's own decision |
| `make`, missing header | `not-found` in `cc1`, 4 places listed | yes |
| `git clone` of a missing path | `not-found` | yes |
| `git init` in `/etc` | `permission-denied` | yes |
| `ssh` to a closed port | `nothing-listening` | yes |
| `java -jar` with a missing file | `not-found` | yes |
| `tar` writing to `/etc` | `permission-denied`, but with a wrong reason | fixed since |
| `pip`, not installed | `command-not-found` | yes |
| `perl`, unreadable file | `permission-denied` | yes |
| `python3`, missing module | nothing | yes, the message says it all |
| `sudo` | `privileges-blocked` | yes |
| `gcc`, missing source | `not-found` | yes |
| `node`, missing module | `not-found` | yes |
| `bash`, `source` of a missing file | `not-found` | yes |
| `docker`, daemon socket missing | `nothing-listening` | yes |
| `curl` to a closed port | `nothing-listening` | yes |
| `bash`, redirection into `/etc` | `permission-denied` | yes |
| `cp` from `/root` | `permission-denied`, directory named | yes |

In containers, without network:

| Image | Failure | Reported |
|---|---|---|
| busybox | missing file, missing command | `not-found`, `command-not-found` |
| busybox, `--read-only` | `touch /x` | `read-only-filesystem` |
| busybox, `--shm-size 64k` | `dd` to `/dev/shm` | `disk-full`, with the Docker default explained |
| curl (Alpine) | connection to localhost | `nothing-listening`, says that localhost is the container |
| curl (Alpine) | `touch /etc/x` as another user | `permission-denied` |
| Eclipse Ditto, `--memory 40m` | `tail /dev/zero` | `out-of-memory`, with the limit |
| empty root directory | missing program | `not-found` |
