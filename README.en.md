# Socle

**Go module shared by the three suites — [Géomètre](https://github.com/maxb1906/geometre) (audit), [Casse](https://github.com/maxb1906/casse) (troubleshooting), [Établi](https://github.com/maxb1906/etabli) (intervention) — and by [Feuillet](https://github.com/maxb1906/feuillet).**

[Français](README.md) · **English**

Module `github.com/maxb1906/socle/v2` (v2: suite reorganisation, December 2026). **The common tool contract is described in [CONTRACT.md](CONTRACT.md)** (French): exit codes 0 to 8, `suite info/run`, `result.json` v2, FR/NL/EN, `<tool>-data/` data folder.

| Package | Purpose |
|---|---|
| `suite`, `suite/conformance`, `cmd/suitecheck` | Suite contract v2 and its conformance kit (run in every tool's CI). |
| `console` | **Shared console engine**: Géomètre, Casse and Établi are three editions (`console/edition`); assessments, targets, local and remote (WinRM) runs, intervention file, window, `bundle` tool. |
| `app`, `cli` | Tool skeletons (Wails or network-free WebView2 GUI, headless CLI, automatic `suite info/run`). |
| `report`, `safety`, `cleanup` | Reports (JSON, HTML, ticket); guarded writes (simulation → summary → confirmation → journal, safety net); Cadastre → Purge exchange format. |
| `i18n`, `config`, `journal`, `datadir`, `winutil`, `winapi`, `winlite`, `eventlog`, `discovery`, `buildinfo`, `testbench`, `uikit` | Translations, common configuration, chained journal, data folder, Windows helpers, event logs, network discovery, test bench, UI kit. |

**Feuillet stays network-free**: `make zeronet` checks the socle packages it imports.

```sh
go get github.com/maxb1906/socle/v2@latest
make all
```

License: [GPL-3.0](LICENSE).
