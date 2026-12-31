# automata-plugin-todo

Automata Todo Go UI plugin rendering the session and workspace plan todolist panel and inspector across the TUI, Web and GUI surfaces.

## Status

Pre-1.0, source-only. The plugin is distributed as source and local builds, not through a package registry. `dev` is the default integration branch and `main` is release-only. Feature and fix PRs target `dev` and are squash-merged; release PRs target `main` from `dev` with a merge commit. GitHub Actions workflows are currently disabled; run the local gates.

## Build and install

Prerequisites: Go 1.22. From a fresh clone:

```sh
bash scripts/bootstrap-dev.sh
go test ./...
go build -o /tmp/automata-plugin-todo .
```

`bootstrap-dev.sh` clones the pinned `automata-plugin-sdk` sibling listed in `deps.toml` and installs the commit hook.

## Package layout

| File                                        | Contents                                                                                                                                                                            |
| ------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `main.go`                                   | Plugin entrypoint; registers the Todolist pane, control and `Alt-O` keybinding, loads session todo state and plan state, and serves the plugin JSON-RPC methods through `sdk.Serve` |
| `plugin.toml`                               | Manifest v2 declaring TUI, Web and GUI pane, control and keys capabilities                                                                                                          |
| `main_test.go`, `manifest_contract_test.go` | Panel rendering, plan merge, fallback and manifest v2 contract tests                                                                                                                |
| `deps.toml`                                 | Pinned `automata-plugin-sdk` commit used by bootstrap                                                                                                                               |

## Quickstart

Build the plugin, place it and its manifest in a workspace layer, and validate it:

```sh
go build -o /tmp/automata-plugin-todo .
mkdir -p .automata/plugins/automata-todo
cp plugin.toml /tmp/automata-plugin-todo .automata/plugins/automata-todo/
automata extensions plugins validate --root .
```

The panel reads session items from `.automata/sessions/<session>/todo.json` and a workspace plan through the session plan pointer; the todo REPL-Tool writes both. See [automata-repl-tool-todo](../automata-repl-tool-todo/README.md).

## Documentation

- Plugin contract and implementation: [plugin.toml](plugin.toml), [main.go](main.go)
- Related REPL-Tool: [automata-repl-tool-todo](../automata-repl-tool-todo/README.md)
- Umbrella docs: [plugin authoring](../automata/docs/plugin-authoring.md), [extensions](../automata/docs/extensions.md), [install](../automata/docs/install.md), [clients](../automata/docs/clients.md)

## Contributing

Use Angular commit messages with a DCO `Signed-off-by:` trailer (`git commit -s`), and open PRs against `dev`. See [CONTRIBUTING.md](CONTRIBUTING.md), [GOVERNANCE.md](GOVERNANCE.md) and [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md).

Install hooks with `bash scripts/install-hooks.sh`. Run `bash scripts/ci/gates.sh`, `bash scripts/gates/config.sh` and `python3 scripts/ci/hygiene.py` before review; a missing tool is exit 2, never green. GitHub Actions workflows are currently disabled.

## Security

Follow [SECURITY.md](SECURITY.md) to report vulnerabilities; do not open a public issue for an exploitable defect.

## License

Licensed under MIT OR Apache-2.0. See [LICENSE-MIT](LICENSE-MIT) and [LICENSE-APACHE](LICENSE-APACHE).
