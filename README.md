# CPA Provider Extensions

This repository builds one CLIProxyAPI v7 native dynamic plugin containing:

- deterministic `combo/<name>` routing;
- ClinePass API-key access;
- Command Code API-key access;
- OpenCode Go API-key access.

The implementation targets CLIProxyAPI v7.2.128's C ABI and model plugin schema. Provider behavior is based on the 9router catalog at commit `15223724c3e1ad898e84ef6e0cc1686cbafc8290`; the adapters are implemented in Go against CPA's host callbacks.

## Configuration

Place the built library in CPA's plugin directory and configure it under the plugin ID (`cpa-provider`):

```yaml
plugins:
  enabled: true
  dir: ~/.cli-proxy-api/plugins
  configs:
    cpa-provider:
      enabled: true
      clinepass:
        api_keys:
          - "cp_..."
          # - "cp_backup_..."
      command_code:
        api_keys:
          - "user_..."
          # - "user_backup_..."
      opencode_go:
        api_keys:
          - "..."
          # - "backup-key..."
      combos:
        coding:
          members:
            - "commandcode/deepseek/deepseek-v4-pro"
            - "cline-pass/deepseek-v4-pro"
            - "opencode-go/deepseek-v4-pro"
          rules:
            - when:
                tools: true
              members:
                - "cline-pass/glm-5.2"
                - "commandcode/zai-org/GLM-5"
```

Clients refer to the combo as `combo/coding`. A rule is evaluated in declaration order; its member list replaces the combo default list. Unsupported capabilities are skipped, never silently converted. Key selection is round-robin among eligible keys, with per-key in-memory quarantine after retryable failures.

The first release supports text/tool OpenAI Chat Completions requests and responses. The pinned catalog does not advertise image or file input yet, so those requests are rejected or routed away rather than flattened silently. Streaming failover is only possible before the first visible output chunk. Provider endpoints are fixed to the official URLs and use CPA's global host transport.

## Install from CPA Plugin Store

Add this registry source to CPA, then install **CPA Provider Extensions** from the Plugin Store:

```yaml
plugins:
  enabled: true
  store-sources:
    - https://raw.githubusercontent.com/woyin/CPAProvider/main/registry.json
```

Releases ship native packages for **Linux x64**, **Windows x64**, **Intel macOS x64**, and **Apple Silicon macOS ARM64**. CPA selects the package matching its own operating system and architecture. Each ZIP contains exactly the platform's `cpa-provider` dynamic library and is verified against the release `checksums.txt` before installation.

For a manual installation, unpack the matching release ZIP below CPA's configured `plugins.dir`, ideally into its platform directory: `plugins/linux/amd64/`, `plugins/windows/amd64/`, `plugins/darwin/amd64/`, or `plugins/darwin/arm64/`. CPA also accepts the library directly in `plugins.dir`.

## Build and test

The plugin must be built with a Go toolchain compatible with the CPA binary. The checked-in module targets Go 1.26 and CPA v7.2.128.

```bash
go mod download
go test ./...
go build -buildmode=c-shared -o cpa-provider.dylib .
```

Use `cpa-provider.so` on Linux. Real API-key tests are intentionally not part of the default test suite.
