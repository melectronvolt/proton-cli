# Restricted build

Use the `restricted` Go build tag for the five-service edition. Ordinary builds continue to provide the original command set. Check the version before signing in.

```sh
CGO_ENABLED=0 go build -tags=restricted -trimpath -o proton ./cmd/proton
./proton --version
./proton account login --qr
./proton mail messages list --limit 5 -o json
./proton account logout --yes
```

The version line must contain `(restricted)`. The command tree includes Mail, Drive, Calendar, Contacts, Meet, their local indexes, and account login, inspection and logout. The binary omits the Pass service, Pass commands, the generic API command, account exports, key and session administration, and the self-updater. A separate local directory, `proton-cli-restricted` under the user configuration directory, stores this build's sessions and any indexes you create.

The authenticated HTTP transport accepts only the selected product API families on the built-in HTTPS origins, including after redirects. A Pass scope request is refused. Drive file blocks use a separate storage client and short-lived storage tokens. Reading an invitation reply in Mail leaves Calendar unchanged.

For writes, use `--dry-run` when the action supports a preview, then `--yes` for the intended action. Downloads and exports also require explicit approval. Use `--output json --no-input` for scripts. The configuration file cannot restore excluded commands. Diagnostic logging, the completion cache and the update check are disabled.

## Trust boundary

The build limits what this executable can do. A Proton session can carry more rights. A process that can read the user's session files or replace the executable remains trusted. Use a separate operating system account for untrusted programs. For independent vault protection, configure an [extra password in Proton Pass](https://proton.me/support/pass-extra-password) in a trusted Proton app. Never supply it to this build.

## Offline verification

```sh
just test-fast
go test -tags=restricted -run '^TestRestricted' ./internal/cli ./internal/proton
go list -tags=restricted -deps ./cmd/proton
```

The dependency list must omit the Pass service and both the Pass and raw API command packages. Test network policies with a fake transport only.
