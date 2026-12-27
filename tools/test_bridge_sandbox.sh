#!/usr/bin/env bash
# Run only on an isolated Linux CI runner, with synthetic paths and credentials.
set -euo pipefail
fixture=$(mktemp -d /srv/console-sandbox-XXXXXXXX)
trap 'rm -rf -- "$fixture"' EXIT
install -d -m 0750 "$fixture/endpoint/config" "$fixture/endpoint/bin" "$fixture/state" "$fixture/socket"
install -m 0700 "$1" "$fixture/bridge"
install -m 0700 "$2" "$fixture/registry-test"
printf 'synthetic endpoint\n' > "$fixture/endpoint/bin/endpoint"
printf 'credentials_file = "config/credentials.toml"\nlisten_address = "127.0.0.1:9443"\n[listen_protocols.http2]\n' > "$fixture/endpoint/config/server.toml"
printf '[[main_hosts]]\nhostname = "vpn.example.com"\n' > "$fixture/endpoint/config/hosts.toml"
printf '[[client]]\nusername = "example-device"\npassword = "synthetic-example"\n' > "$fixture/endpoint/config/credentials.toml"
chmod 0640 "$fixture/endpoint/config/credentials.toml"
printf 'unrelated\n' > "$fixture/endpoint/unrelated"
python3 - "$fixture" <<'PY'
import json, os, sys
p = sys.argv[1]
with open(p + "/bridge.json", "w") as f:
    json.dump({"Install": p + "/endpoint", "Executable": "bin/endpoint",
               "Main": "config/server.toml", "Hosts": "config/hosts.toml",
               "Unit": "example-endpoint.service", "Address": "192.0.2.10",
               "State": p + "/state", "Socket": p + "/socket/agent.sock",
               "Peer": 65532}, f)
os.chmod(p + "/bridge.json", 0o600)
PY
"$fixture/bridge" --registry-access "$fixture/bridge.json" > "$fixture/rendered"
printf '[Service]\nReadWritePaths=%s/endpoint/config\nReadOnlyPaths=%s/endpoint/config/server.toml %s/endpoint/config/hosts.toml %s/endpoint/bin/endpoint\n' "$fixture" "$fixture" "$fixture" "$fixture" > "$fixture/expected"
diff -u "$fixture/expected" "$fixture/rendered"
# An aliased path is not eligible for a generated policy.
ln -s "$fixture/endpoint/config" "$fixture/endpoint/alias"
sed 's@config/server.toml@alias/server.toml@' "$fixture/bridge.json" > "$fixture/alias.json"
chmod 0600 "$fixture/alias.json"
if "$fixture/bridge" --registry-access "$fixture/alias.json"; then exit 1; fi
rm "$fixture/endpoint/alias"
rw=$(sed -n 's/^ReadWritePaths=//p' "$fixture/rendered")
ro=$(sed -n 's/^ReadOnlyPaths=//p' "$fixture/rendered")
base=(--quiet --wait --pipe --collect -p ProtectSystem=strict -p NoNewPrivileges=yes -p CapabilityBoundingSet=CAP_CHOWN -p "ReadWritePaths=$fixture/state $fixture/socket" --setenv="REGISTRY_SANDBOX_FIXTURE=$fixture")
systemd-run "${base[@]}" --setenv=REGISTRY_SANDBOX_WRITABLE=no "$fixture/registry-test" -test.run '^TestRegistrySandbox$' -test.v
systemd-run "${base[@]}" -p "ReadWritePaths=$fixture/state $fixture/socket $rw" -p "ReadOnlyPaths=$ro" --setenv=REGISTRY_SANDBOX_WRITABLE=yes "$fixture/registry-test" -test.run '^TestRegistrySandbox$' -test.v
systemd-run "${base[@]}" -p "ReadWritePaths=$fixture/state $fixture/socket $rw" -p "ReadOnlyPaths=$ro" /bin/bash -eu -c '
  for path in "$1/endpoint/config/server.toml" "$1/endpoint/config/hosts.toml" "$1/endpoint/bin/endpoint" "$1/endpoint/unrelated"; do
    if (printf x > "$path") 2>/dev/null; then exit 1; fi
    tmp=$(mktemp "$1/endpoint/config/.probe-XXXXXXXX")
    if mv -f "$tmp" "$path" 2>/dev/null; then exit 1; fi
    rm "$tmp"
  done
' sandbox "$fixture"
echo "PASS: real systemd registry replacement and protected files"
