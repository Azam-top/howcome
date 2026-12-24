# Tasks

Status of the first release. Order matters: each step is tested before the next starts.

- [x] 1. Engine: run a command under ptrace with a seccomp filter, follow all processes, pass the exit status through
- [x] 2. Transparency tests: status, output, environment, limits, signals, job control, background processes
- [x] 3. Record failed calls with decoded paths and addresses
- [x] 4. Capture printed text and match it to failed calls
- [x] 5. Choose the process and the failure to report
- [x] 6. Explain: paths, access, starting programs
- [x] 7. Explain: ports and connections
- [x] 8. Explain: limits, disk, locks
- [x] 9. Explain: signals and the out-of-memory killer
- [x] 10. Reports: text, JSON, cleaning of untrusted text
- [x] 11. Real-program evaluation in containers, with recorded results: `docs/evaluation.md`
- [x] 12. Security review with tests; performance measurements
- [x] 13. Documentation, CI, release workflow
- [x] 14. Final check from a clean checkout

Open, and for the owner to decide:

- [x] Choose a licence: MIT
- [ ] Run CI once on GitHub; the workflows have not run yet
- [ ] Run the tests on real arm64 hardware; so far it is only compiled
