# aliae 🌱

Cross platform shell management.

> **THIS IS A PERSONAL FORK.**
> **FOR THE OFFICIAL PROJECT, GO TO [aliae.dev](https://aliae.dev) AND [JanDeDobbeleer/aliae](https://github.com/JanDeDobbeleer/aliae).**
> Inno/WinGet is not supported on this fork, only scoop, homebrew and manual.
> The developer of this personal fork uses *git bash*, *bash*, *zsh*, and *fish*
> normally, so other shells may not get the same treatment.

[![License][license]](LISENCE)

![Release Status][release-status]

[![Release][release-badge]][release]

![GitHub Downloads][gh-downloads]

## Documentation

[![Documentation][docs-badge]][docs]

This repo was made with love using GitKraken.

[![GitKraken shield][kraken]][kraken-ref]
<!-- markdownlint-disable first-header-h1 -->

## Fork summary vs upstream main

This fork includes upstream `main` through
[`eb894e2`](https://github.com/JanDeDobbeleer/aliae/commit/eb894e26f732d084dcb87a9016b08be579912a47).

- **Git Bash and Scoop.** The fork detects Git Bash through Scoop shims, normalizes Windows
  paths for Git Bash, and supports internal and external `cygpath` backends. It automatically
  converts Windows PATH and CDPATH entries in WSL.
- **Init and path defaults.** In the fork, `--tty-only` defaults to true and checks stdin.
  Upstream defaults it to false and checks stdout when enabled. The fork checks whether PATH
  and CDPATH entries exist when `ifExists: true` is set. Upstream checks by default.
- **Configuration and diagnostics.** The fork recommends `extends` for composing shared
  configuration files and supports `if` on `extends` entries. It provides `aliae validate`,
  `aliae get config`, `aliae get variables` with a shell detection trace, and
  `aliae get benchmark`. Use `--no-legacy-includes` to disable `!include` and `!include_dir`.
  The fork also supports path-valued environment variables with directory fallback.
- **Startup and scripts.** The fork caches resolved configuration and rendered init output.
  Go embedders can call `config.LoadConfigWithCacheDirectory` to place the resolved
  configuration cache in an application-owned directory. Script state stays in Aliae's state directory.
  Embedded runtimes can also persist `hasCommand` results with `UseCommandCache`.
  A cached executable is checked at its saved path, and a miss expires after 30 seconds.
  On Windows, uncached lookups with an absolute PATH share a directory index for one configuration load.
  Aliae verifies candidates using the standard lookup and keeps PATH and PATHEXT precedence.
  Git aliases can read a selected Git config file directly to avoid starting Git during init.
  It supports a filesystem stat timeout, weighted OSC progress with a root-only internal phase,
  inline Python and Perl for aliases and scripts, and stateful scripts that run once or on an
  interval. Use `aliae state` to inspect or clear script state. Fish and Nushell functions can
  carry descriptions.
- **Templates.** The fork exposes `.Env`, `.Var`, `.ShellLike`, and `.WSL`, along with
  `fileExists`, `dirExists`, `hasCommandNoCache`, `setArg`, and `progress`.
  The fork-only `fileExists` and `dirExists` check existence and type, and resolve relative
  paths from `.Home`. The upstream `pathAccessible` and `dirAccessible` resolve relative
  paths from the current working directory and also check read or traversal permissions
  on Unix. On Windows, the upstream helpers use a successful filesystem stat and
  `dirAccessible` also checks that the path is a directory.
  In the fork, `.ConfigPath` resolves to the config file and `.ConfigDir` to its directory.
  Upstream uses `.ConfigPath` for the directory.
- **Distribution.** The fork publishes its own release assets and GitHub Pages docs. It uses
  [its own Scoop bucket](https://github.com/trajano/scoop-bucket) for Windows and
  [its own Homebrew tap](https://github.com/trajano/homebrew-tap).
  Upstream uses MSIX packages for WinGet.

## Join the community

[![Discord][discord]][discord-link]

## ❤ Support ❤

[![GitHub][github-badge]][github-sponsors] - One time support, or a recurring donation?

[![Ko-Fi][kofi-badge]][kofi] - No coffee, no code.

[release-status]: https://img.shields.io/github/actions/workflow/status/jandedobbeleer/aliae/release.yml?branch=main
[release-badge]: https://img.shields.io/github/v/release/jandedobbeleer/aliae?label=Release
[release]: https://github.com/JanDeDobbeleer/aliae/releases/latest
[license]: https://img.shields.io/github/license/JanDeDobbeleer/aliae.svg
[gh-downloads]: https://img.shields.io/github/downloads/jandedobbeleer/aliae/total?color=pink&label=GitHub%20Downloads
[docs-badge]: https://img.shields.io/badge/Docs-GitHub%20Pages-blue
[docs]: https://trajano.github.io/aliae/
[kraken]: https://img.shields.io/badge/GitKraken-Legendary%20Git%20Tools-teal?style=plastic&logo=gitkraken
[kraken-ref]: https://www.gitkraken.com/invite/nQmDPR9D
[discord]: https://img.shields.io/discord/1023597603331526656
[discord-link]: https://discord.gg/n7E3DkXssv
[github-badge]: https://img.shields.io/badge/-Sponsor-fafbfc?logo=GitHub%20Sponsors
[github-sponsors]: https://github.com/sponsors/JanDeDobbeleer
[kofi-badge]: https://img.shields.io/badge/Ko--fi-Buy%20me%20a%20coffee!-%2346b798.svg
[kofi]: https://ko-fi.com/jandedobbeleer
