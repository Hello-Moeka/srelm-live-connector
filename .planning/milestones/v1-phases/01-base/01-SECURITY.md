---
phase: "01"
slug: "base"
status: verified
threats_open: 0
asvs_level: 1
created: "2026-11-04"
---

# Phase 01 - Security

> Retroactive STRIDE audit reconstructed from the completed foundation implementation and tests.

---

## Trust Boundaries

| Boundary | Description | Data Crossing |
|----------|-------------|---------------|
| Plugin package -> host importer | ZIP/directory content is untrusted | Manifest, executable paths, plugin files |
| Manifest/entry -> child process | Declared command and permissions cross into the OS | Process arguments, capability declarations |
| Host environment -> child process | Child processes must not inherit unrelated secrets | Environment variables, data-directory paths |
| Plugin process -> host | Plugin output and lifecycle events are untrusted | JSON Lines actions, logs, errors, exit status |
| Host -> plugin process | Events cross the process boundary | Normalized event envelopes |

---

## Threat Register

| Threat ID | Category | Component | Severity | Disposition | Mitigation | Status |
|-----------|----------|-----------|----------|-------------|------------|--------|
| T-01-01 | Tampering | plugin importer and updater | high | mitigate | ZIP entry validation, traversal rejection, symlink rejection, size limits, and rollback-safe replacement are covered by importer/update tests | closed |
| T-01-02 | Elevation of Privilege | manifest and process entry | high | mitigate | Unsafe names, absolute entries, undeclared permissions, and invalid commands are rejected before launch | closed |
| T-01-03 | Information Disclosure | child-process environment | high | mitigate | Plugin environment is allowlisted and drops secret-like variables while preserving the plugin data directory | closed |
| T-01-04 | Denial of Service | IPC queues and frames | high | mitigate | Overlong/malformed lines are recoverable, queue saturation and write timeout fail explicitly, and heartbeat loss terminates the process tree | closed |
| T-01-05 | Tampering | protocol and manifests | medium | mitigate | Contract versions, required fields, schema validation, and forbidden legacy fields are enforced | closed |

*Status: open / closed*
*Severity: critical > high > medium > low*
*Disposition: mitigate / accept / transfer*

---

## Accepted Risks Log

No accepted risks.

---

## Security Audit Trail

| Audit Date | Threats Total | Closed | Open | Run By |
|------------|---------------|--------|------|--------|
| 2026-11-04 | 5 | 5 | 0 | Codex retroactive audit |

---

## Sign-Off

- [x] All threats have a disposition
- [x] Accepted risks are documented or absent
- [x] `threats_open: 0` is confirmed
- [x] `status: verified` is set in frontmatter

**Approval:** verified 2026-11-04
