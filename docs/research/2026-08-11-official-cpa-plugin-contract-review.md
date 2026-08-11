# Official CPA plugin-contract review

Date: 2026-08-11
Scope: the official Chinese CLIProxyAPI plugin documentation and the official
source files it links to, compared with the current `CPAProvider` worktree and
its published `v0.1.0` release. This is a research note, not an implementation
change.

## Executive result

The native-plugin architecture is broadly aligned: the plugin exports the C
ABI entry point, declares only the model-registrar/model-router/executor
capabilities it implements, uses `static` executor scope, and performs its
upstream HTTP and stream lifecycle through `host.http.*`. Those choices follow
the official execution and host-callback contracts. [Plugin development](https://github.com/router-for-me/CLIProxyAPIDocs/blob/main/docs/cn/plugin/development.md), [Executor](https://github.com/router-for-me/CLIProxyAPIDocs/blob/main/docs/cn/plugin/executor.md), [Host callbacks](https://github.com/router-for-me/CLIProxyAPIDocs/blob/main/docs/cn/plugin/host-callbacks.md)

The immediate compatibility risk is distribution, not the in-process ABI:
the published `v0.1.0` release has the required macOS ARM64 archive with its
dynamic library at the zip root, but publishes
`cpa-provider_0.1.0_checksums.txt` instead of the exact `checksums.txt` asset
name required by the host. The store installer will therefore not find the
checksum asset. [Official release-package contract](https://github.com/router-for-me/CLIProxyAPIDocs/blob/main/docs/cn/plugin/development.md#%E6%8F%92%E4%BB%B6%E5%95%86%E5%BA%97%E5%8F%91%E5%B8%83%E6%A0%BC%E5%BC%8F), [current v0.1.0 release](https://github.com/woyin/CPAProvider/releases/tag/v0.1.0)

## Comparison and actions

| Priority | Current state | Official contract / recommendation | Action |
| --- | --- | --- | --- |
| P0 | Release `v0.1.0` has `cpa-provider_0.1.0_darwin_arm64.zip` and `cpa-provider_0.1.0_checksums.txt`. | A GitHub-release installation must locate `<pluginID>_<version>_<goos>_<goarch>.zip` **and an asset named exactly `checksums.txt`**; the zip root must directly contain the target dynamic library. [Official release-package contract](https://github.com/router-for-me/CLIProxyAPIDocs/blob/main/docs/cn/plugin/development.md#%E6%8F%92%E4%BB%B6%E5%95%86%E5%BA%97%E5%8F%91%E5%B8%83%E6%A0%BC%E5%BC%8F) | Re-publish the checksum asset under the exact name `checksums.txt` (or cut a corrected `v0.1.1`). Do not rename the existing platform archive. The checked-in release workflow already produces the correct name for subsequent releases; verify the hosted assets after publishing. |
| P1 | `registry.json` uses `schema_version: 1` and explicit `install.type: github-release`, but omits `version`. | Schema version 1 and a GitHub repository URL are valid for GitHub-release installation. `version` is optional and only a display fallback; the effective install version comes from the latest release tag, after an optional leading `v` is removed. [Official release-package contract](https://github.com/router-for-me/CLIProxyAPIDocs/blob/main/docs/cn/plugin/development.md#%E6%8F%92%E4%BB%B6%E5%95%86%E5%BA%97%E5%8F%91%E5%B8%83%E6%A0%BC%E5%BC%8F), [official plugin-store validator](https://github.com/router-for-me/CLIProxyAPI/blob/main/internal/pluginstore/registry.go) | Add `"version": "0.1.0"` when the corrected release is available, and bump it for each release. It is not needed for installation correctness, but improves the pre-fetch store listing and makes the registry self-describing. Keep `install.type` explicit. |
| P1 | README states only macOS ARM64 is available; the release workflow now builds Linux amd64, macOS amd64/arm64, and Windows amd64. | CPA discovers platform libraries with `.dylib` on macOS, `.so` on Linux/FreeBSD, and `.dll` on Windows, and searches platform-specific directories before the plugin root. [Plugin discovery](https://github.com/router-for-me/CLIProxyAPIDocs/blob/main/docs/cn/plugin/development.md#%E6%8F%92%E4%BB%B6%E6%96%87%E4%BB%B6%E5%8F%91%E7%8E%B0) | Keep the README restricted to the assets actually published. Once the workflow’s additional archives are released, update the install matrix and document both Store installation and manual placement under `plugins/<GOOS>/<GOARCH>/` (or the fallback plugin root). |
| P1 | The registration metadata exposes `ConfigFields` named `enabled`, `clinepass`, `command_code`, `opencode_go`, and `combos`. | The host itself owns `plugins.configs.<pluginID>.enabled` and `priority`; `ConfigFields` are for rendering the plugin’s own configuration, and plugins must still validate their own fields during register/reconfigure. [Configuration semantics](https://github.com/router-for-me/CLIProxyAPIDocs/blob/main/docs/cn/plugin/development.md#%E9%85%8D%E7%BD%AE%E8%AF%AD%E4%B9%89), [registration contract](https://github.com/router-for-me/CLIProxyAPIDocs/blob/main/docs/cn/plugin/development.md#%E7%94%9F%E5%91%BD%E5%91%A8%E6%9C%9F) | Remove `enabled` from `ConfigFields` to avoid a second UI control for a host-owned setting. Keep the four plugin-owned fields and their existing activation validation. This is an inference from the ownership split in the official docs, rather than an explicit host rejection rule. |
| P1 | README pins CPA `v7.2.128`; the plugin returns the `pluginabi.SchemaVersion` compiled from that module. | In the pinned official source, C `ABIVersion = 1` and RPC registration `SchemaVersion = 2`; the host requires an exact native ABI match, while it accepts a plugin registration schema no newer than its own. Schema version therefore tracks the JSON registration contract separately from the native ABI. [Pinned ABI constants](https://github.com/router-for-me/CLIProxyAPI/blob/v7.2.128/sdk/pluginabi/types.go), [official loader](https://github.com/router-for-me/CLIProxyAPI/blob/v7.2.128/internal/pluginhost/loader_unix.go), [official RPC client](https://github.com/router-for-me/CLIProxyAPI/blob/v7.2.128/internal/pluginhost/rpc_client.go) | Treat the CPA SDK dependency as the compatibility authority. Add a small ABI/host-version compatibility test or release check that loads the built artifact into the pinned CPA version, and declare the tested CPA range in README/release notes. Do **not** hard-code schema `1` merely because the prose documentation’s registration snippet still shows `1`; the linked official source and the pinned SDK both specify `2`. |
| P2 | `model_router` returns `Handled: false` for non-OpenAI/chat-completions requests and returns `self` only for configured Combo or catalog models; the executor declares chat-completions in/out. | A router should return `Handled: false` for requests it does not recognize; a self-target needs an executor that allows static models and supports the active input/output formats. An executor must declare at least one input and output format, and should use the translated `Payload` rather than re-guessing the client protocol. [Model router](https://github.com/router-for-me/CLIProxyAPIDocs/blob/main/docs/cn/plugin/model-router.md), [Executor](https://github.com/router-for-me/CLIProxyAPIDocs/blob/main/docs/cn/plugin/executor.md) | Retain the current limited protocol surface. Add contract tests for rejected `responses`/`anthropic` routes and for the declared `chat-completions` path, so later protocol additions cannot accidentally overclaim executor support. |
| P2 | Provider requests use `host.http.do` / stream callbacks, carry `host_callback_id`, and close upstream streams in deferred cleanup. | Plugins should prefer `host.http.*` so the host retains proxy, transport, and request-log control; stream resources should be explicitly closed. [Host callbacks](https://github.com/router-for-me/CLIProxyAPIDocs/blob/main/docs/cn/plugin/host-callbacks.md), [Executor](https://github.com/router-for-me/CLIProxyAPIDocs/blob/main/docs/cn/plugin/executor.md) | Preserve this architecture. Extend tests to cover close-on-all-error paths and verify no secret-bearing headers or request bodies reach logs; the official guidance explicitly prohibits logging keys, tokens, credential JSON, or sensitive request bodies. [Security guidance](https://github.com/router-for-me/CLIProxyAPIDocs/blob/main/docs/cn/plugin/development.md#%E5%BC%80%E5%8F%91%E5%BB%BA%E8%AE%AE) |

## Compatibility and packaging checklist

- Compile the dynamic library against the declared CPA SDK and keep the native
  ABI value supplied by that SDK; test against the exact CPA binary version
  advertised to users. [Official ABI basics](https://github.com/router-for-me/CLIProxyAPIDocs/blob/main/docs/cn/plugin/development.md#abi-%E5%9F%BA%E7%A1%80)
- Preserve the filename/plugin-ID identity: `cpa-provider.dylib`,
  `cpa-provider.so`, or `cpa-provider.dll` maps to the configuration key and
  store ID `cpa-provider`. The ID must match the host’s documented identifier
  pattern. [Plugin discovery](https://github.com/router-for-me/CLIProxyAPIDocs/blob/main/docs/cn/plugin/development.md#%E6%8F%92%E4%BB%B6%E6%96%87%E4%BB%B6%E5%8F%91%E7%8E%B0)
- For every GitHub release, upload exactly
  `cpa-provider_<version>_<goos>_<goarch>.zip` for each supported target plus
  one exactly named `checksums.txt`; each archive must contain the library
  directly at its root. The current host also accepts a version-suffixed
  library filename, but the documented unsuffixed filename is the portable
  packaging choice. [Official release-package contract](https://github.com/router-for-me/CLIProxyAPIDocs/blob/main/docs/cn/plugin/development.md#%E6%8F%92%E4%BB%B6%E5%95%86%E5%BA%97%E5%8F%91%E5%B8%83%E6%A0%BC%E5%BC%8F), [official asset selector](https://github.com/router-for-me/CLIProxyAPI/blob/v7.2.128/internal/pluginstore/github.go)
- Keep registry schema 1 for this GitHub-release plan, retain the required
  identity fields (`id`, `name`, `description`, `author`, `repository`), and
  use an `https://github.com/<owner>/<repo>` repository URL. [Official release-package contract](https://github.com/router-for-me/CLIProxyAPIDocs/blob/main/docs/cn/plugin/development.md#%E6%8F%92%E4%BB%B6%E5%95%86%E5%BA%97%E5%8F%91%E5%B8%83%E6%A0%BC%E5%BC%8F)
- Validate the installed result through `GET /v0/management/plugins`: both
  `registered` and `effective_enabled` must be true. Installing a plugin
  enables its per-plugin config but does not switch on global
  `plugins.enabled`. [Official verification flow](https://github.com/router-for-me/CLIProxyAPIDocs/blob/main/docs/cn/plugin/development.md#%E6%9C%80%E5%B0%8F%E9%AA%8C%E8%AF%81%E6%B5%81%E7%A8%8B)

## Evidence inspected in this repository

- `go.mod`: CPA SDK pinned to `github.com/router-for-me/CLIProxyAPI/v7 v7.2.128`.
- `abi.go`: C ABI export, registration, model router, executor declarations,
  and host HTTP/stream callback bridge.
- `registry.json`: third-party store record.
- `.github/workflows/release.yml`: current packaging workflow.
- GitHub release `v0.1.0`: the currently published assets cited above.
