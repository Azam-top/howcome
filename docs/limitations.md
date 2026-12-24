# Limitations

## Speed

Median times on an 8-core x86-64 machine with Linux 7.3:

| Command | Without | With | Factor |
|---|---:|---:|---:|
| `true` | 0.6 ms | 5.6 ms | |
| `python3 -c pass` | 14 ms | 28 ms | 2.0 |
| `./configure` of zlib | 751 ms | 565 ms | 0.75 |
| `make -j8` of zlib | 2.21 s | 2.48 s | 1.12 |
| `ls -lR /usr/include` | 0.18 s | 1.01 s | 5.6 |
| 200,000 calls of `stat` | 0.26 s | 3.12 s | 12 |
| 500 MB through a pipe in 4 KiB blocks | 0.47 s | 2.81 s | 6.0 |

The cost is per watched system call, so programs that calculate are not slowed down. That `configure` gets faster was reproducible, and its results were the same. The reason has not been investigated.

## What it cannot see

- **Decisions of the program itself**: failed assertions, compile errors, wrong input. There is no failed system call behind them.
- **Failures on other machines** and in processes the command did not start, such as a Docker container started through the Docker daemon.
- **32-bit programs**, and calls made through io_uring.
- **Host names that cannot be resolved.** The answer comes over the network and is not an error of a system call.
- **Messages inside large blocks of output**: 8 KiB or more at once on standard output, 32 KiB on standard error.
- **Translated messages.** The error text is recognised in English only. File names, symbols such as `EACCES` and numbers work in any language. `LC_ALL=C` helps.
- **Processes of other users.** For a port held by one, it names the user but not the program.
- **Control groups version 1.** A process killed for lack of memory is then recognised less surely.

## When it may name the wrong cause

A finding labelled `matched` is about an error that the program really printed. That error need not be the reason the program gave up: it may print one, carry on and fail later for a reason of its own. `howcome` takes many such cases into account, but cannot know them all.

## Effects on the command

- It cannot gain privileges, so `sudo`, `su` and `ping` on some systems fail. This does not apply if `howcome` runs as root.
- It cannot be traced by another program.
- If the tracer is killed, the command is killed too.
- A file on a network drive that does not respond can hold up the lookup, and with it the command.
