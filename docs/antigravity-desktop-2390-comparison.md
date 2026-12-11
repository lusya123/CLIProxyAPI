# Antigravity Hub 2.39.0 request comparison

On 2026-12-11, the official macOS Antigravity App, official `agy` CLI, and this CPA branch completed real inference using one authorized account. An equal-input replay of the desktop's Hydrogen High request through CPA initially had 42 non-identity JSON differences. With the opt-ins below, it had zero: field names, values, and JSON types matched after excluding six fresh request/session identifiers. This is a bounded compatibility result, not complete client equivalence or evidence that account restrictions have been eliminated.

A subsequent [App lifecycle observation](antigravity-app-lifecycle-2390.md) measured connection reuse, idle close, and periodic requests, and validated an opt-in 90-second shared pool. It does not expand the original TLS or payload result into full equivalence.

## Alignment target

The implementation target is the official **Antigravity App**, currently verified at 2.39.0 on macOS arm64. "Hub" refers to the App's observed `antigravity/hub` wire identifier and updater naming; it is not a separately installed official product. Preserve that observed identifier rather than inventing `antigravity/app`.

The CLI observations below are historical comparison evidence only. Do not adopt the CLI-specific UA, changelist, `auth_method=consumer` suffix, or TLS extension/group profile as the App target. If future App and CLI observations differ, use the App capture for this branch. Current executor code uses the App identity, and the observed inference TLS lists match the App rather than the CLI.

This target decision does not expand the verified coverage: DNS, native TCP behavior, complete TLS details, background calls, and complete multi-turn behavior remain open as described below.

## Verified references

| Client | Version | Runtime changelist | Result |
|---|---|---|---|
| Official desktop Hub | 2.39.0 | 1038497264 | UI-generated Hydrogen High request returned `OK` |
| Official `agy` CLI | 1.5.29 | 1041714785 | Hydrogen Low and High requests succeeded |
| CPA upstream baseline | `8aaf875c8dddf577d47f57b01206bdffa255ddbb` | Hub mapping ended at 2.37.0 / 1033035865 | Requests already succeeded for this account |
| This branch | Hub 2.39.0 mapping | 1038497264 | Equal-input replay and subsequent direct request returned HTTP 200 / `OK` |

The installed desktop was upgraded from 2.0.1 to 2.39.0 using the official download. Its SHA512, Google code signature (Team EQHXZ8M8AV), notarization, Info.plist version, and language-server stamp were checked. The old app was retained as a local backup. The official app's migration also installed the separate Antigravity IDE 2.10.0; this is not the Hub version being emulated.

Sources: [official downloads](https://antigravity.google/download/), [Hub updater manifest](https://antigravity-hub-auto-updater-974169037036.us-central1.run.app/manifest/latest-arm64-mac.yml), [CLI updater manifest](https://antigravity-cli-auto-updater-974169037036.us-central1.run.app/manifests/darwin_arm64.json). The download page still displayed CLI 1.5.16, while its installer feed supplied 1.5.29; the CLI binary's manifest digest was verified.

## Changes

```yaml
oauth:
  providers:
    antigravity:
      advertise-http11-alpn: true
      preserve-gemini-tool-schemas: true
      preserve-gemini-max-output-tokens: true
```

All three options default to false. The version fallback and known version-to-CL mapping now include the verified Hub 2.39.0 pair. Unknown future manifests do not acquire an invented CL.

`advertise-http11-alpn` adds the HTTP/1.1 ALPN offer to executor transports, with cache separation when the setting changes. It does not affect every independent SDK catalog transport.

`preserve-gemini-tool-schemas` retains already upstream-compatible Gemini declaration schemas. Default cleanup otherwise removes constraints including enum and minLength, and rewrites descriptions. Native Gemini translation also preserves ProtoJSON numeric strings, such as `"minLength":"1"`, when enabled. The first preservation implementation left 13 string-to-number differences; the final converter option removed them. Function-name normalization, plugin normalization, and final configured payload rules remain in their existing order. Claude and legacy defaults retain their behavior. This option does not make arbitrary third-party schemas upstream-compatible.

`preserve-gemini-max-output-tokens` retains explicit caller limits on Gemini requests that would otherwise lose them. Known catalog limits still cap the value. Missing limits are not synthesized by this option, and final payload overrides/filters remain authoritative.

## Equal-input experiment

The reference was the desktop's actual `gemini-4-hydrogen-high` inference payload, including system instruction, tools, contents, labels, and generation settings. It was submitted to CPA's native Gemini streaming endpoint, with fresh request/session identifiers. The local test credential used the project observed in the same account's successful official request; its earlier third-party credential file had a different project. No universal project ID was hardcoded into CPA.

Both clients sent `POST /v1internal:streamGenerateContent` using HTTP/1.1. The observed header names/order, Hub UA, Content-Type, and Accept-Encoding matched. Authorization values were redacted and were not compared. The JSON matched except for:

- `requestId`
- `request.sessionId`
- `request.labels.cascade_id`
- `request.labels.request_id`
- `request.labels.root_cascade_id`
- `request.labels.trajectory_id`

The official body was 100,029 bytes and the final CPA body 100,670 bytes. Parsed JSON equality does not imply byte equality. Original IDs were not reused. The final observed replay returned HTTP 200 / `OK`, with 23,423 input tokens. After removing instrumentation and restarting the ordinary build, another direct request returned HTTP 200 / `OK`, again with 23,423 input tokens (21,374 cached). Thinking-token counts varied; this was not a performance benchmark.

An earlier plain OpenAI request had only 52 input tokens, while the official CLI supplied 19,214. Identical user text does not supply an identical agent context. The desktop also issued a separate Flash Lite checkpoint request. CPA does not automatically reconstruct the official runtime's complete context or background behavior from a short OpenAI message.

## Observation boundaries

TLS was observed separately using an encrypted-byte pass-through tunnel. With ALPN enabled, the captured CPA inference ClientHello matched the desktop's cipher-suite, extension, supported-version, supported-group, and ALPN lists and ordering. Randoms, key shares, tickets, all extension contents, session resumption, and connection lifetimes were not proven equivalent. The CLI has different extension/group lists from the desktop; both cannot be claimed as one identical fingerprint.

HTTP payloads were inspected in a separate experiment using a temporary process-scoped certificate authority. No CA was installed into system/user trust and certificate verification was never disabled. macOS Go required a diagnostic build overlay using `x509.SetFallbackRoots`; that overlay and its CA are not part of this branch. The final direct verification used the normal build with no observation environment or credential proxy. Both task-owned observers were stopped.

Credentials, tokens, complete official prompts, and raw captured requests are excluded from the repository. Only the bounded observations and synthetic regression tests are published here.

Independent catalog transport, complete OAuth/eligibility/telemetry flows, other models, tool execution, and multi-turn continuations were not exhaustively compared. No load test, account rotation, account sharing, or recovery of a suspended account was performed. A successful request does not identify the earlier suspension trigger.

The [official FAQ](https://antigravity.google/docs/faq/) distinguishes supported execution of the unmodified runtime (`agy -p`, ACP and related integrations) from direct credential use in third-party raw model proxies. It also documents quotas and a suspension appeal path. Protocol compatibility does not change those service rules.

## Validation

Focused executor tests cover actual stream/nonstream requests, unchanged defaults, constraint/type preservation, generation aliases, and final payload filtering/overrides. Existing Gemini converter tests also pass. Both standard and diagnostic builds succeeded.

The first final full-suite run had one timeout in the unchanged AIStudio cancellation/conductor test. Three isolated repetitions passed. The subsequent full-suite run passed: 114 packages with tests and 26 packages without tests.

```sh
go test ./internal/runtime/executor ./internal/translator/antigravity/gemini \
  -run 'TestAntigravityObserved|TestConvertGeminiRequestToAntigravity' -count=1
go build -o /tmp/cli-proxy-api ./cmd/server
go test -p 4 -timeout=120s ./...
```

For the earlier CLI-only TLS experiment and passive observer instructions, see [the CLI comparison](antigravity-live-comparison.md). Its CLI-specific differences must not be mistaken for the later desktop results above.
