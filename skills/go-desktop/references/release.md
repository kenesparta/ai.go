# Desktop release and signing

How `cmd/desktop` is built, code-signed, notarized and updated safely in CI. Release workflows and updater manifests are stack-specific and use Wails CLI (`wails build`) plus OS signing tools and cryptographic signature verification.

## DSK-13 Signed builds and signed HTTPS updates

An auto-updater downloads executable code onto every user's machine, so the update channel has the same trust boundary as your release keys. Keep three separate signing credentials strictly in protected CI secrets — never committed to git and never readable by pull-request workflows:

| Credential | Protects | Where it lives |
|---|---|---|
| Ed25519 update-manifest key pair | Signs every release archive and manifest checksum; the desktop binary embeds only the **public** key (`crypto/ed25519`) and refuses any update whose signature fails | Private key: CI secret `DESKTOP_UPDATER_PRIVATE_KEY` in a tag-protected environment; public key: committed constant in `internal/desktop` |
| Apple Developer ID Application certificate + notarization API key | Signs the macOS `.app`/`.dmg` bundle (`codesign --options runtime`) and notarizes it (`xcrun notarytool submit --wait` + `xcrun stapler staple`) | CI secrets `APPLE_CERTIFICATE_P12`, `APPLE_CERTIFICATE_PASSWORD`, `APPLE_SIGNING_IDENTITY`, `APPLE_NOTARY_KEY_ID`, `APPLE_NOTARY_ISSUER_ID`, `APPLE_NOTARY_KEY` |
| Windows Authenticode certificate / Trusted Signing | Signs the `.exe` binary and NSIS/MSI installer so SmartScreen trusts the publisher | Runner signing service or HSM reached in CI (`signtool` / Azure Trusted Signing) |

Unsigned or unnotarized builds trigger macOS Gatekeeper blocks and Windows SmartScreen warnings that train users to ignore security prompts. An update endpoint over plain HTTP or without cryptographic signature verification gives anyone who controls DNS, a proxy or a CDN cache remote code execution on every install.

**Bad**: plain HTTP update URL, committed private key, unsigned build.

```go
// No TLS, no signature check: any MITM replaces the desktop executable.
resp, _ := client.Get("http://updates.example.internal/orders-desktop-manifest.json")
```

```bash
# release.sh committed in repo
export DESKTOP_UPDATER_PRIVATE_KEY="$(cat keys/updater.key)" # leaked in git history forever
```

**Good**: HTTPS-only update check verifying an Ed25519 signature over canonical manifest bytes in Go before downloading or staging an update, paired with a tag-only release workflow.

```go
// internal/desktop/updater.go — verify signature over manifest bytes before trusting any download URL.
func VerifyUpdateManifest(pub ed25519.PublicKey, manifestJSON, sig []byte) (UpdateManifest, error) {
	if !ed25519.Verify(pub, manifestJSON, sig) {
		return UpdateManifest{}, errors.New("update manifest signature invalid")
	}
	var m UpdateManifest
	dec := json.NewDecoder(bytes.NewReader(manifestJSON))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return UpdateManifest{}, fmt.Errorf("decode update manifest: %w", err)
	}
	u, err := url.Parse(m.DownloadURL)
	if err != nil || u.Scheme != "https" || u.Host != "releases.example.com" {
		return UpdateManifest{}, errors.New("update download url not allowed")
	}
	return m, nil
}
```

```yaml
# .github/workflows/release-desktop.yml (excerpt): runs only on signed release tags in a protected environment
on:
  push:
    tags: ["v*.*.*"]
permissions:
  contents: write
jobs:
  build:
    environment: desktop-release
    steps:
      - uses: actions/checkout@<pinned-sha>
      - uses: actions/setup-go@<pinned-sha>
        with: { go-version-file: go.mod }
      - run: npm ci --prefix cmd/desktop/ui
      - run: go test -race ./internal/desktop/...
      - name: Build release binary
        working-directory: cmd/desktop
        run: wails build -clean -ldflags "-s -w" -trimpath
      # Sign & notarize macOS bundle (codesign + notarytool + stapler) or Windows Authenticode sign,
      # then sign manifest with DESKTOP_UPDATER_PRIVATE_KEY from protected environment secrets.
```

Pin every GitHub Action to a full commit SHA (SEC-19), keep release builds stripped only on desktop/CLI artifacts (`-trimpath -ldflags "-s -w"`, PRF-13), and keep `go version -m` buildinfo intact so vulnerability verification still inspects shipped modules (VUL-51). Back up the updater Ed25519 private key offline: losing it strands existing installations on their current version.

## Pitfalls

- Rotating or losing the updater private key without a migration plan: existing desktop installs reject every future update signature (DSK-13).
- Triggering the release signing job on `pull_request`: a fork PR can exfiltrate signing secrets (DSK-13, SEC-12).
- Verifying only TLS without verifying an Ed25519 signature over the update manifest and SHA-256 of the downloaded archive: a compromised release bucket ships arbitrary code (DSK-13).
- Shipping a Wails `-debug` build to users: leaves browser devtools enabled and dev origins open (DSK-10, DSK-16).
