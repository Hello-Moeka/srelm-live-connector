---
phase: "03"
slug: "live"
status: verified
threats_open: 0
asvs_level: 1
created: "2026-11-04"
---

# Phase 03 - Security

> Verification of the threat registers authored across 03-01 through 03-04.

---

## Trust Boundaries

| Boundary | Description | Data Crossing |
|----------|-------------|---------------|
| Bilibili HTTP API -> base | Untrusted room, Wbi, session, and public-key responses enter the local process | HTTP status, cookies, JSON, Wbi material, host/token data |
| Bilibili WSS -> decoder | Untrusted binary frames and compressed payloads enter protocol parsing | WebSocket frames, zlib/Brotli data, op=5 business packets |
| Base -> Wails frontend | Only redacted authentication and connection views may cross the bridge | QR display state, account name/UID, connection state, diagnostic codes |
| Base -> local disk | Session material must remain encrypted and outside repository/plugin data | DPAPI ciphertext, timestamps |
| Normalized event -> plugin | Plugins receive structured business events, never connection or credential objects | v1 event envelope and minimal business data |
| Real live room -> user/game | Human acceptance validates visible event-to-effect correspondence | Timing, overlay state, count changes, recovery outcome |

---

## Threat Register

| Threat ID | Category | Component | Severity | Disposition | Mitigation | Status |
|-----------|----------|-----------|----------|-------------|------------|--------|
| T-03-01 | Information Disclosure | QR authentication | critical | mitigate | Narrow AuthView DTOs and redaction tests prevent cookies, polling keys, and refresh tokens from reaching logs or UI | closed |
| T-03-02 | Spoofing | QR polling generation | high | mitigate | Login generation invalidation prevents an old poll from replacing a newer session | closed |
| T-03-03 | Information Disclosure | DPAPI session file | critical | mitigate | Current-user DPAPI, fixed entropy, atomic persistence, corruption quarantine, and ciphertext tests protect session data | closed |
| T-03-04 | Elevation of Privilege | Wails authentication bindings | high | mitigate | Bindings accept high-level actions only; arbitrary cookies and endpoint URLs are not accepted | closed |
| T-03-05 | Information Disclosure | live connection views | critical | mitigate | Connection DTO whitelists and redaction tests exclude cookies, room tokens, and WSS authentication keys | closed |
| T-03-06 | Denial of Service | packet decoder | high | mitigate | Frame validation, 16 MiB decompression bound, depth limit, and malformed-packet tests bound resource use | closed |
| T-03-07 | Spoofing | WSS endpoint | high | mitigate | Connections require TLS WSS and hosts returned by `getDanmuInfo`; users cannot inject a WSS URL | closed |
| T-03-08 | Race Condition | session cancellation | high | mitigate | Single-supervisor ownership, context cancellation, and race tests prevent concurrent writers and stale state writes | closed |
| T-03-09 | Tampering | `DispatchOp5` | high | mitigate | Type checks, numeric validation, size bounds, invalid-packet tests, and unknown-command isolation are enforced | closed |
| T-03-10 | Information Disclosure | fixtures and dispatch logs | critical | mitigate | Raw platform packets are excluded from history/logging and payload whitelists are tested | closed |
| T-03-11 | Denial of Service | plugin dispatch | medium | mitigate | Per-plugin queues and error isolation continue delivery to healthy subscribers | closed |
| T-03-12 | Elevation of Privilege | event payload | high | mitigate | Plugins receive only `events.Event` with normalized fields; host connections and credentials are not serializable into the envelope | closed |
| T-03-13 | Denial of Service | reconnect supervisor | high | mitigate | Reconnect delay is capped, hosts rotate, terminal errors stop retrying, and cancellation stops the loop | closed |
| T-03-14 | Tampering | old-generation callbacks | high | mitigate | Generation guards and cancellation tests permanently discard stale callbacks and events | closed |
| T-03-15 | Information Disclosure | diagnostics and UAT | critical | mitigate | DTO/log redaction tests and outcome-only acceptance records exclude credentials and raw packets | closed |
| T-03-16 | Repudiation | acceptance evidence | medium | mitigate | `03-UAT.md` records date, test intent, and pass/fail outcomes without account secrets | closed |
| T-03-SC | Tampering | dependencies and fixtures | medium | mitigate | `go.sum`, `go mod verify`, module licensing review, and credential-free fixtures preserve dependency and test provenance | closed |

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
| 2026-11-04 | 17 | 17 | 0 | Codex verification of plan threat registers |

---

## Sign-Off

- [x] All threats have a disposition
- [x] Accepted risks are documented or absent
- [x] `threats_open: 0` is confirmed
- [x] `status: verified` is set in frontmatter

**Approval:** verified 2026-11-04
