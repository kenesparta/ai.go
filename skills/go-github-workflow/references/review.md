# OWASP CI/CD review for Go

Trace one change through a PR, a builder, the released Go binary and any deployment (GIT-01). Label each risk with the requested edition and `CICD-SEC-` plus its number. Record scope, verified evidence, gaps, impact and remediation. Distinguish a confirmed failure from an inaccessible control. A local workflow alone cannot establish production posture.

| Risk | Evidence to obtain |
|---|---|
| 1 | Follow approvals, required check identities, signed revisions, tag rules and manual triggers through promotion (GIT-04, GIT-05). |
| 2 | Inspect administrators, release apps, bot grants, stale access, strong authentication and token policy. Identify who can change the protections. |
| 3 | Check private module resolution, `go.sum`, workspace overrides, reviewed toolchain, action and image pins, and shared cache writers (SEC-19). |
| 4 | Trace untrusted inputs and artifacts across reusable workflows, scripts and isolated runners. Inspect inline YAML, job overrides and each checkout (GIT-03). |
| 5 | Compare effective job permissions and OIDC trust conditions with approved repository, workflow, environment, ref and audience. |
| 6 | Record secret names and scope only. Check lifetime, rotation, masking, cache, logs and artifact exposure. |
| 7 | Compare inherited settings, runner patching and isolation against policy. Check CODEOWNERS precedence and drift. |
| 8 | Verify installed apps, webhooks and integrations by owner, repositories, permission, data shared and revocation path. |
| 9 | Verify the artifact digest, builder identity and reviewed source in a trusted record. Compare with embedded Go build information (GIT-07). |
| 10 | Verify audit retention and tested alerts for access, workflow, integration, release and environment changes (SEC-29). |

**Bad** Report that every risk passed because the workflow parses, checksums match and a ruleset snapshot matches.

**Good** Report the matching settings with scope. If the publishing workflow and digest are available but the builder identity, inherited controls and app inventory are inaccessible, mark those checks unknown. Identify the exact evidence needed to close each gap.
