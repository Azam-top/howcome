# howcome

[![CI](https://github.com/Azam-top/howcome/actions/workflows/ci.yml/badge.svg)](https://github.com/Azam-top/howcome/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Azam-top/howcome)](https://github.com/Azam-top/howcome/releases/latest)
[![Licence: MIT](https://img.shields.io/badge/licence-MIT-blue)](LICENSE)

**Put `howcome` in front of a failing Linux command, and it tells you what the error message left out.** Which program has the port. Which directory refused access. Which part of the path is missing.

![A node server fails because port 3000 is in use. howcome adds that python3, process 81317, has the port.](docs/images/demo.svg)

```
curl -fLo howcome "https://github.com/Azam-top/howcome/releases/latest/download/howcome-linux-$(uname -m)" && chmod +x howcome
./howcome cat /etc/shadow
```

One static binary. No root, no configuration, no network, no AI: every fact in a report was looked up on your system.

## Another example

"No such file or directory", although the file is right there:

```
$ howcome ./deploy.sh
howcome: ./deploy.sh: no such file or directory
howcome: could not start /home/sam/deploy.sh: its lines end the Windows way
  - /home/sam/deploy.sh exists. What is missing is the interpreter named in its first line
  - The first line ends in a carriage return, so the kernel looks for "/bin/bash\r"
  try: sed -i 's/\r$//' /home/sam/deploy.sh
  direct: execve in process 8388 failed with ENOENT
```

## How it works

Linux gives a failing program only an error number. Which directory refused access, who has the port or which limit was reached is known to the kernel at that moment and then lost. `howcome` watches the failing system calls of the command and everything it starts, matches them to what is printed, and looks up the facts while the process is still there.

If it finds no cause, it says so.

## Install

Linux 5.3 or later on x86-64 or arm64, including containers. Either download the binary as shown above and move it to a directory in your `PATH`, or, with Go:

```
go install github.com/Azam-top/howcome@latest
```

Checksums are attached to every [release](https://github.com/Azam-top/howcome/releases).

## Use

```
howcome [options] [--] command [argument...]

  -a, --all            also list the other failures that were seen
      --json           write the report as JSON
  -o, --output FILE    write the report to FILE instead of standard error
```

The command runs as usual, with the same input, output and exit status. `howcome` itself exits with 125 if it fails, 126 if the command cannot be started and 127 if it is not found.

In a container, mount the binary: `docker run -v "$PWD/howcome:/howcome:ro" --entrypoint /howcome IMAGE COMMAND`.

## What it explains

- missing files, dangling links, relative paths that start somewhere unexpected
- refused access: which directory or file, to whom and why
- programs that will not start: missing interpreter, Windows line endings, wrong architecture, not in `PATH`
- ports and connections: who has the port, whether anything listens
- limits: open files, inotify, processes, memory, disk space, inodes
- file locks: who holds them
- signals: the out-of-memory killer, crashes, calls blocked by seccomp

All codes are listed in [docs/findings.md](docs/findings.md), and the JSON format is in [docs/json.md](docs/json.md).

## How sure it is

| Label | Evidence |
|---|---|
| `matched` | The program printed this error, or named this file or address, after the call failed |
| `direct` | The kernel reported it: a fatal signal, or a program that could not be started |
| `likely` | It failed shortly before the end, but nothing firmly ties it to what was printed |

## Before you use it

- **It slows some programs down.** A parallel C build took 12% longer. A program that does little but look at files can take 12 times as long. See [docs/limitations.md](docs/limitations.md).
- **`sudo` inside the command does not work.** Write `sudo howcome command` instead.
- **Debuggers and strace do not work inside it.** A process can have only one tracer.
- **Read a report before you publish it.** It contains paths, user names, process names and a line of output.

## Compared with strace

[strace](https://strace.io) shows every system call, and you find the one that matters. `howcome` picks that one, ties it to the message the program printed, and adds what strace does not know, such as which process has the port. When you want to see everything, use strace.

## Contributing

Did it name the wrong cause, or none? [Tell me](https://github.com/Azam-top/howcome/issues/new?template=wrong-cause.yml): that is the most useful report. See [CONTRIBUTING.md](CONTRIBUTING.md) for the rest and [ARCHITECTURE.md](ARCHITECTURE.md) for the design.

## Licence

[MIT](LICENSE)
