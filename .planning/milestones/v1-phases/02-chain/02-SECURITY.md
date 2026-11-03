---
phase: "02"
slug: "chain"
status: verified
threats_open: 0
asvs_level: 1
created: "2026-11-04"
---

# Phase 02 - Security

> Retroactive STRIDE audit reconstructed from the completed plugin, input-hook, overlay, configuration, and GUI implementation.

---

## Trust Boundaries

| Boundary | Description | Data Crossing |
|----------|-------------|---------------|
| Browser -> overlay HTTP server | Browser-source requests are untrusted | Runtime state, image assets, access token |
| Desktop input -> low-level hooks | Keyboard and mouse input cross a privileged capture boundary | Key events, button events, emergency actions |
| Plugin configuration -> runtime | User-edited configuration and rules are untrusted | Overlay mode, hotkeys, ports, rules, user filters |
| Host -> plugin page | Read/write bindings cross the Wails bridge | Plugin config, editable files, status |
| Target window -> overlay | Foreign windows are untrusted | Window handle, title match, geometry |

---

## Threat Register

| Threat ID | Category | Component | Severity | Disposition | Mitigation | Status |
|-----------|----------|-----------|----------|-------------|------------|--------|
| T-02-01 | Information Disclosure | overlay HTTP endpoints | high | mitigate | Per-install random tokens, method checks, unknown-asset rejection, and token validation protect overlay state and assets | closed |
| T-02-02 | Elevation of Privilege | global input hooks | critical | mitigate | High-level mode policy limits fullscreen capture, ordinary input passes through elsewhere, hotkey conflicts are rejected, and keyup ownership is retained | closed |
| T-02-03 | Tampering | plugin files and rules | high | mitigate | File binding rejects path escapes and symlinks; config/rule parsing rejects invalid or conflicting values and preserves corrupt evidence | closed |
| T-02-04 | Spoofing | window-follow target | medium | mitigate | Handles must be real, visibility/foreground/geometry are checked, and topmost style is read back before placement | closed |
| T-02-05 | Denial of Service | config, HTTP, and overlay lifecycle | high | mitigate | Port ranges, random tokens, occupied-port fallback, bounded status handling, and safe defaults prevent invalid startup state | closed |
| T-02-06 | Repudiation | user-visible acceptance | medium | mitigate | Automated probe evidence and dated user acceptance are recorded separately without credentials | closed |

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
| 2026-11-04 | 6 | 6 | 0 | Codex retroactive audit |

---

## Sign-Off

- [x] All threats have a disposition
- [x] Accepted risks are documented or absent
- [x] `threats_open: 0` is confirmed
- [x] `status: verified` is set in frontmatter

**Approval:** verified 2026-11-04
