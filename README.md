<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="ui/public/logo-dark.svg">
    <img src="ui/public/logo-light.svg" alt="AllMy TrustTunnel Manager" width="560">
  </picture>
</p>

<p align="center">
  <a href="https://github.com/mkaand/allmy-trusttunnel/releases/latest"><img src="https://img.shields.io/badge/releases-GitHub-blue" alt="Release"></a>
  <a href="https://github.com/mkaand/allmy-trusttunnel/actions/workflows/verify.yml"><img src="https://github.com/mkaand/allmy-trusttunnel/actions/workflows/verify.yml/badge.svg?branch=master" alt="CI"></a>
  <a href="https://github.com/mkaand/allmy-trusttunnel/pkgs/container/allmy-trusttunnel"><img src="https://img.shields.io/badge/GHCR-container-blue" alt="GHCR"></a>
  <img src="https://img.shields.io/badge/Docker-Compose-2496ed" alt="Docker Compose">
  <img src="https://img.shields.io/badge/Linux-amd64-FCC624" alt="Linux amd64">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-green" alt="MIT license"></a>
</p>

# AllMy TrustTunnel Manager

An independent console for operators of an existing TrustTunnel endpoint. The web application manages client identities and annotations. Operators retain responsibility for the VPN installation, network policy, certificates, DNS, access gateway and server upgrades. This project has no affiliation with the TrustTunnel maintainers.

## Features

- Manage existing endpoint clients: create, edit, suspend, enable, rotate passwords and delete.
- Export verified TOML profiles or scan a locally rendered QR code. New exports use the fixed server display name **AllMy TrustTunnel**, independently of the client username or device label.
- Monitor real aggregate and optional per-client traffic, with interactive history, hover/touch details and responsive light/dark layouts.
- Keep endpoint installation, network policy and authentication gateway under operator control.
- Deploy verified Manager releases by immutable image digest with recovery and single-image retention.

## Screenshots

The following screenshots show the v0.1.5 interface; instance identifiers and connection QR content have been redacted.

### Overview

| Dark theme | Light theme |
| --- | --- |
| ![Overview, dark theme](docs/screenshots/overview-dark.png) | ![Overview, light theme](docs/screenshots/overview-light.png) |

### Devices and settings

| Devices | Settings |
| --- | --- |
| ![Device management](docs/screenshots/devices.png) | ![Integration and access settings](docs/screenshots/settings.png) |

### Connection profiles

| Profile dialog | QR code dialog (redacted) |
| --- | --- |
| ![Connection profile](docs/screenshots/connection-profile.png) | ![Redacted QR code](docs/screenshots/connection-qr.png) |

### Mobile layout

<p>
  <img src="docs/screenshots/mobile-overview.png" alt="Mobile overview" width="280">
  <img src="docs/screenshots/mobile-traffic.png" alt="Mobile traffic chart and tooltip" width="280">
</p>

## Compatibility

The initial adapter targets Linux amd64, systemd, file-based credentials and HTTP/2 over verified TLS. TrustTunnel 1.3.1 has been checked for discovery and official TOML and deep-link export with synthetic credentials. Registry edits and failure recovery use isolated fixtures. A live endpoint restart is outside the automated suite. Other detected versions remain read-only. Use an installation whose executable and configuration files are owned by the bridge user, with no group or world write access. Symlinks at these file paths are rejected.

The bridge reads `credentials_file`, the HTTP/2 listener and the main TLS host list. Explicitly supply the advertised address when the bind address is private or unspecified. Override the public port for NAT and set `Probe` to the reachable local TLS listener if necessary. The TLS name is independent of the address. The bridge checks the certificate chain, hostname and h2 ALPN. It reads aggregate sessions and byte counters from an already configured loopback metrics endpoint. TrustTunnel 1.3.1 also supports per-user counters via the opt-in /clients endpoint. The manager discards IPs and filters usernames against the registry. Missing counters appear as N/A. A registered account does not imply a session.

## Build and verification

Use the Go version in `go.mod`, a C compiler and Node 24. Build the UI before compiling the embedded web server.

```sh
python3 tools/privacy.py
(cd ui && npm ci && npm run build && npx playwright install chromium --only-shell && npm test)
python3 tools/privacy.py
python3 -B tools/test_update.py
go mod verify
go vet ./...
go test ./...
go build -trimpath ./...
```

An optional `EP_TEST_SETTINGS` pointing at a trusted bridge configuration enables the exporter integration test. It stages synthetic rows in a temporary directory, executes the installed export CLI and verifies its output without changing the configured registry. Keep this environment variable unset in shared CI. Review the allowlists and run a separate private denylist scan against local instance values before the first commit, each pull request and each release. The generic scanner catches common leaks and cannot identify every private string. Inspect the complete staged diff, workflow logs and image metadata before publication.

## Instance layout

Keep the entire instance outside the source tree. The paths in `deploy` are examples. Use a dedicated mode 0700 root-owned directory, with no shared group or untrusted writers. Set up these entries before the first start.

| Entry | Access and purpose |
| --- | --- |
| `bridge.json` | Root 0600. Start with `bridge.json.example`. Client management is available by default for supported endpoint versions. |
| `settings.json` | Root 0640, readable by the dedicated application group. Start with `settings.json.example`. |
| `bin` and `vault` | Root 0700. The latter holds suspended identities, the lock, recovery journal and receipt. |
| `bridge` | Root 0750, dedicated application group. The broker owns the socket and validates Linux peer credentials. |
| `viewer` and `data` | Dedicated application UID and GID, mode 0700. Contains the SSH socket and SQLite WAL database respectively. |
| `compose.yaml` and `.env` | Install the Compose template and supply `PANEL_UID` and `LOCAL_PORT`. Match the numeric UID and GID to `Peer`, accounting for namespace remapping. The updater supplies `PANEL_IMAGE`. |
| `updater.json` | Root 0600. Set `Repository` to the exact repository name including owner and `RepositoryID` to its numeric ID. Optional boolean `AllowPublic` defaults to false. |

Install the bridge unit under its supplied name and adjust the example paths. Keep the systemd sandbox. For authorized writes add only the parent of the registry to `ReadWritePaths` in a unit override. Atomic renames need directory access. Prefer a dedicated registry directory. Protect the main configuration and hosts file separately when co-located.

### Registry access policy (v0.1.5)

For new and existing installations, the installed bridge binary supports the root-only, read-only `--registry-access` mode with the installation's usual bridge JSON as its next argument. It discovers the native registry using the endpoint's actual `credentials_file`, and prints a systemd service drop-in without touching either installation or starting any service. It rejects unsafe aliases, writable/untrusted ancestors, root-level installation exceptions and paths containing systemd metacharacters. No credentials are printed.

Review the output locally and install it as a root-owned drop-in for the **bridge** unit, preserving all existing sandbox directives and bridge/vault write paths. The output adds the registry parent and explicitly protects the main and hosts TOML files and endpoint executable. A directory exception still permits writes to other unprotected entries in that directory: review its contents, prefer a dedicated registry directory and separately protect any other sensitive files. Do not make the entire native installation writable. If the registry uses an unsupported layout, adapt the policy manually with the same least-privilege boundaries.

For an existing installation, the image updater replaces the bridge binary but does not install or replace unit files or drop-ins. After deploying v0.1.5, apply the reviewed drop-in as a separate administrator operation: confirm no pending transaction, back up any existing override, validate the effective unit, reload systemd and restart only the Host Bridge; verify health and registry access. If validation or health fails, restore the previous override, reload and recover the bridge. No native VPN restart is needed to apply this policy; a subsequent confirmed client mutation retains the existing endpoint activation behavior. Re-render/review and restart the bridge if protected files are replaced externally (file bind mounts can retain old inodes). An outdated read-only sandbox now returns a specific registry error before creating a transaction or invoking endpoint activation. The updater and image retention policy are unchanged.

 Deny access to unrelated credentials and private keys. The agent invokes the configured executable for version and isolated export, and systemctl only for the configured unit. Use one console writer and one bridge. Concurrent external writers must honor the same vault lock. Restart the bridge after external path or integration changes.

## Access

The default `closed` mode rejects all web requests on TCP. Connect through an SSH local forward to the separate Unix socket in `viewer`. Match the local browser origin exactly to `PreviewOrigin`. Never proxy the viewer or local administration socket to a public listener. Preview hides private notes and audit actor names, denies mutations and cannot return profiles. It still shows account names and endpoint diagnostics, so restrict SSH access.

For private administration use `Auth` set to `local`, a separate absolute `Admin` socket path and a distinct loopback `AdminOrigin`. For an externally protected installation use HTTPS at the configured `URL`. The console does not authenticate users itself. Configure the external gateway to authenticate every request, including assets and API calls, and block every route that bypasses it. Keep the backend bound to host loopback and restrict local access to trusted operators. Forward only the expected Host and overwrite X-Forwarded-Proto with https at the trusted edge. Disable caching and buffering of credential responses.

Set `Auth` to `proxy` for external authentication, or `local` for private administration over the dedicated socket. No particular gateway, firewall product or deployment topology is required. In proxy mode, authentication is delegated to the configured gateway; audit entries identify the gateway, not individual users. The operator is responsible for restricting access to that gateway. Existing installations using removed signed-token modes must select a supported access mode. Client management is available automatically in the authenticated administration interface on supported endpoints; there is no separate bridge management lock or activation step. Legacy `Observe` fields are accepted but ignored and may be removed from existing instance configurations. Ensure the bridge service has the registry directory write permission described above. The separate diagnostic preview remains read-only. Updating the bridge alone does not require restarting the native endpoint when no registry transaction is pending.

Test unauthenticated denial at the gateway, authenticated access, profile response caching and the read-only preview separately. Enable changes only after checking these boundaries and testing the integration on a disposable endpoint.

## Client operations

Choose Devices to search and filter accounts, change display names independently of usernames, suspend access, rotate a password (secure random by default, or a supplied password of 12–256 bytes) or remove an identity. Operator-supplied passwords are never written into the panel SQLite intent or audit, only the protected host credential transaction. Names use up to 48 lowercase letters, digits, dots, underscores or hyphens, beginning with a letter or digit and excluding consecutive dots. Unknown creation dates remain unknown. Usernames are real authentication identities. Renaming retains the password and audit history. Reimport the profile on affected devices. Metadata-only edits touch SQLite without restarting the server.

For enabled clients select Connection profile to request the official export. The bridge stages the candidate registry and public certificate chain in a temporary private directory. It checks the generated endpoint, TLS verification, authentication fields and protocol before the console renders a QR code locally. The fixed display name is not the TLS hostname or authentication username. Legacy bridge JSON `Profile` values are accepted but ignored; previously imported profiles are not changed. Protect the clipboard and downloaded files. Profile content is excluded from SQLite and audit records.

Credential writes use a revision check, exclusive lock, semantic TOML round trip, upstream exporter validation, durable journal and same-directory atomic replacements. Formatting and comments may change. Suspended credentials remain in the private vault. When no account is enabled, an inaccessible random sentinel keeps the registry nonempty. Changes to live credentials require confirmation and interrupt sessions. After restart the bridge checks systemd and verified TLS. An interrupted write is recovered before the bridge accepts requests. Creation generates a random password; metadata editing does not change credentials. Use Rotate password for a new password, or export a verified connection profile for the current credentials. For live create, rename, enable and rotation, preflight checks the affected active client's export, rather than an unrelated first row. Removing a live account checks a remaining account or the closed-registry sentinel. Mutation failures return fixed codes (validation, duplicate username, stale registry, storage, export validation, activation rollback or unresolved recovery) without raw paths, command output or credentials. If the result is uncertain, refresh the registry and inspect the bridge before retrying; never retry a pending recovery blindly. SQLite records an intent before submission and reconciles it with the bridge receipt after a lost response. An unexpected third-party edit during recovery blocks reconciliation. Investigate with the service stopped and retain the transaction files until resolved.

## Traffic monitoring

TrustTunnel v1.3.1 documents aggregate counters and per-user attribution in [METRICS.md](https://github.com/TrustTunnel/TrustTunnel/blob/v1.3.1/METRICS.md) and [CONFIGURATION.md](https://github.com/TrustTunnel/TrustTunnel/blob/v1.3.1/CONFIGURATION.md). Configure the upstream metrics listener on a trusted loopback address only (for example, 127.0.0.1:1987) and opt in to per-client metrics if authorized. This is a native endpoint configuration change; plan and approve any native restart separately. The manager never enables the listener itself. **TrustTunnel v1.3.1 compatibility:** the metrics HTTP server constructs an HTTP/1 codec ([metrics.rs, line 420](https://github.com/TrustTunnel/TrustTunnel/blob/v1.3.1/lib/src/metrics.rs#L420)), which unwraps the optional HTTP/1 listener settings ([http1_codec.rs, lines 104–110](https://github.com/TrustTunnel/TrustTunnel/blob/v1.3.1/lib/src/http1_codec.rs#L104-L110)). Without `[listen_protocols.http1]`, requests can panic and reset. The Manager skips that combination and displays a warning. An operator can configure HTTP/1.1 alongside HTTP/2 after reviewing the increased public protocol surface and separately approving a native restart. The metrics listener must remain loopback; it has no authentication. The Manager does not edit native configuration or restart the VPN to enable telemetry. Other endpoint versions are not assumed to have compatible metrics.

**Counter directions verified against code:** the v1.3.1 documentation describes inbound/outbound from the opposite perspective. Actual [pipe.rs, lines 82–86](https://github.com/TrustTunnel/TrustTunnel/blob/v1.3.1/lib/src/pipe.rs#L82-L86) and [tunnel.rs, lines 172–176 and 443–444](https://github.com/TrustTunnel/TrustTunnel/blob/v1.3.1/lib/src/tunnel.rs#L172-L176) show Incoming = peer to client = inbound = **download**, Outgoing = client to peer = outbound = **upload**. TCP, datagram and UDP forwarding use these directions. The same raw counters back the per-user JSON summary in [metrics.rs](https://github.com/TrustTunnel/TrustTunnel/blob/v1.3.1/lib/src/metrics.rs#L241-L290). Aggregate protocol series are summed without adding per-user series; per-client sums are not substituted for the aggregate. Stored Received/Sent columns retain their original inbound/outbound meaning, so historical samples are relabeled correctly without a database migration. Values are endpoint-process totals. Rates are measured counter deltas in bits per second using actual elapsed seconds and matching process epoch; missing samples, gaps over 35 seconds, decreasing counters and restarts break the series. The overview lists configured listener codecs including QUIC/HTTP3 when present, not negotiated client sessions; the existing verified HTTP/2 TLS probe and export profile are unchanged. The manager samples every 20 seconds even when the browser is closed. The bridge cache is 10 seconds; background and overview reads share one deduplicated history writer. The chart and live cards use the same newest observed sample when the current scope is available. A real unchanged counter yields zero, not N/A. SQLite history is bounded to 24 hours and 100,000 total rows, with up to 720 recent samples displayed per selected scope. History contains only usernames, counters and sample time/process epoch; no IPs or credentials. The UI refreshes while visible.

## Releases and updates

Maintain only master as a persistent branch. Development uses temporary branches and pull requests. Enable GitHub automatic deletion of merged head branches; remove obsolete branches only after confirming all their work is represented in master. Keep release tags and unmerged work.

Require passing pull request checks on master and restrict tag creation. Use a package linked to the repository; review its visibility and access independently of repository visibility. A matching semantic version tag at the tip of master runs verification again and publishes the single-platform image, release metadata, bridge and checksums. Verify package visibility and the release before the first deployment. Protect release assets and tags against replacement. Publication authority is a trust boundary because a release includes a privileged bridge.

Install `tools/update.py` and the supplied update service and timer after reviewing them. The instance needs Python 3, GitHub CLI with read access to repository contents, Docker Compose, Buildx and registry read access (authenticated for private packages). Configure a dedicated read-only deployment identity outside the checkout. Run `systemctl daemon-reload` and initiate `console-update.service` once. Verify the active record, container health, bridge socket and access boundary before enabling the bridge unit at boot and the daily timer. The updater reads the release from the pinned repository (private by default; public only with explicit opt-in), checks the tag ancestry, asset digests, raw manifest, image config and OCI labels, then waits for health. It journals the switch before replacing the bridge. Recovery restores the preceding verified Manager on failed activation or finishes scoped cleanup after success. No earlier release is needed for bootstrap. Only exact superseded or failed candidate image references are removed. A failed cleanup leaves the journal for a retry. The updater never installs or updates endpoint software.

### Public-repository migration

Changing repository visibility does not automatically update installed updater scripts or package access. Before changing visibility, review all historical commits, pull requests and comments, Actions logs and artifacts, release assets, and GHCR image metadata and layers for private data. Review license and tag/branch protection separately. Public repository visibility and public package visibility are distinct decisions.

For existing installations, stop the Manager updater timer during this separately authorized maintenance, confirm there is no pending transaction, back up the updater script/config, install the reviewed v0.1.6 updater and explicitly set `AllowPublic` to true only if a public repository is intended. Keep the exact existing repository name and numeric ID pinned. Keep the deployment credentials outside the checkout and retain read access to the package (if private). Validate the release/tag and immutable image access and updater health before re-enabling the timer. The new release workflow supports either visibility; neither it nor the updater changes repository or package visibility. All digest, revision, architecture, release asset and retention checks remain in force. An old updater deliberately rejects a public repository. Do not change native endpoint settings for this migration.

## License

AllMy TrustTunnel Manager's original source code and associated documentation are available under the [MIT License](LICENSE).

The independently distributed TrustTunnel endpoint is licensed under the [Apache License 2.0](https://github.com/TrustTunnel/TrustTunnel/blob/v1.3.1/LICENSE). Third-party dependencies, libraries, and base-image components retain their own licenses and notices; the Manager's MIT license does not replace or relicense them.

For diagnostics check the bridge unit, application container health and the local transaction state. Stop the timer before maintenance. Manager shutdown requires only its own container, bridge and timer. Keep the vault and SQLite state together during maintenance.
