# Tasks

Status of the first release. Order matters: each step is tested before the next starts.

- [ ] 1. Engine: run a command under ptrace with a seccomp filter, follow all processes, pass the exit status through
- [ ] 2. Transparency tests: status, output, environment, limits, signals, job control, background processes
- [ ] 3. Record failed calls with decoded paths and addresses
- [ ] 4. Capture printed text and match it to failed calls
- [ ] 5. Choose the process and the failure to report
- [ ] 6. Explain: paths, access, starting programs
- [ ] 7. Explain: ports and connections
- [ ] 8. Explain: limits, disk, locks
- [ ] 9. Explain: signals and the out-of-memory killer
- [ ] 10. Reports: text, JSON, cleaning of untrusted text
- [ ] 11. Real-program evaluation in containers, with recorded results
- [ ] 12. Security review with tests; performance measurements
- [ ] 13. Documentation, CI, release workflow
- [ ] 14. Final check from a clean checkout
