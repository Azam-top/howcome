# JSON report

`howcome --json command` writes one JSON object when the command has ended, also if it succeeded. Use `--output FILE` to keep it apart from the command's own output.

| Field | Type | Meaning |
|---|---|---|
| `schema` | number | Version of this format, now 1 |
| `program` | string | Name of the command, without arguments |
| `started` | boolean | Whether the command could be started |
| `exit_status` | number or null | Exit status, or null if a signal ended it |
| `signal` | string | Name of that signal, such as `SIGKILL`; absent otherwise |
| `finding` | object or null | The explanation, or null if there is none |
| `other_failures` | array of strings | Only with `--all` |
| `internal_error` | string | Present if the analysis itself failed |

Fields of `finding`. Those marked * are absent if they do not apply.

| Field | Meaning |
|---|---|
| `code` | See [findings.md](findings.md) |
| `certainty` | `matched`, `direct` or `likely` |
| `summary` | One sentence; the subject is `process` |
| `process`, `pid` | The process the finding is about |
| `call`*, `error`* | The system call and the name of its error |
| `path`*, `address`* | What the call was about |
| `printed`* | The line it was matched to |
| `facts`, `suggestions` | Arrays of strings, possibly empty |

All text has been cleaned of control characters and cut to about 400 bytes.
