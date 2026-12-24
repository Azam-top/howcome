# Security

Please report a vulnerability privately with [Report a vulnerability](https://github.com/Azam-top/howcome/security/advisories/new), not in a public issue. Only the latest release is supported.

`howcome` runs the command you give it with your own privileges and reads the memory of the processes it traces. Of particular interest are:

- a traced program that makes `howcome` crash, hang, open or change something it should not
- control sequences of a traced program that reach the terminal through a report
- command arguments, environment variables or file contents that appear in a report

The intended boundaries are in [docs/specification.md](docs/specification.md#security-boundaries).
