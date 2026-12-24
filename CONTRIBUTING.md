# Contributing

**The most useful report is a wrong or missing cause.** Open an issue with the command, its output and the report of `howcome --all`. A wrong cause is treated as the most serious kind of bug.

## Changing the code

You need Linux on x86-64 or arm64 and Go.

```
go vet ./...
go test ./...
```

- [ARCHITECTURE.md](ARCHITECTURE.md) says which package does what.
- A new explanation needs a test in `findings_test.go` that causes the failure for real, and a line in [docs/findings.md](docs/findings.md).
- Explanations state only what was looked up. If a fact cannot be found out, leave it out.
- `howcome` only reads. It never changes anything on the system.
- For a larger change, open an issue first, so that no work is wasted.

Good places to start: programs that word an error in their own way (`phrases` in `internal/diagnose/text.go`), and kinds of failure in `docs/findings.md` that have no test yet, such as `quota-exceeded` and `immutable-file`.
