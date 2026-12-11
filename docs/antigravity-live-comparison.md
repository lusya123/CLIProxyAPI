# Antigravity CLI comparison, 2026-12-11

> Historical CLI-only experiment. The later [Hub 2.39.0 comparison](antigravity-desktop-2390-comparison.md) includes actual desktop requests, decoded HTTP payload comparison, and additional compatibility options.

This branch adds an opt-in ALPN adjustment and a passive TLS observation tool. It does **not** establish complete request parity, identify the cause of an account suspension, or guarantee that an account will avoid restrictions.

The baseline was upstream commit `8aaf875c8dddf577d47f57b01206bdffa255ddbb`, built with Go 1.26.10 on macOS arm64. The official reference was `agy 1.5.29`, obtained through the manifest linked by Google's official CLI installer, with its SHA512 verified. The previously installed desktop app was 2.0.1 and was not the reference used for successful inference.

One existing account was used for both clients. Its ordinary OAuth refresh and catalog lookup succeeded. The official CLI completed its normal browser sign-in. No account pool, rotation, concurrent load test, or suspended-account recovery was used.

| Observation | Official agy 1.5.29 | Baseline CPA | CPA with ALPN enabled |
|---|---|---|---|
| Model used for comparison | gemini-4-hydrogen-low | same | same |
| Result | SUCCESS, `OK.` | HTTP 200, `OK` | HTTP 200, `OK` |
| Inference ClientHello ALPN | `http/1.1` | absent | `http/1.1` |
| Catalog connection ALPN | `http/1.1` | absent | absent on the independent SDK probe path |
| Model discovery | `agy models`: 4 Hydrogen variants | SDK catalog helper: 18 models | `/v1/models`: 18 after first inference |
| Reported input tokens | 19,214 | not retained | 52 |

After removing the temporary observer, the patched loopback server completed another direct inference with HTTP 200. Its `/v1/models` endpoint initially returned an empty list after startup and returned 18 models after the first inference. The catalog and CLI lists are different presentation surfaces, so this observation alone does not demonstrate a provider protocol defect.

The prompt was `Reply with exactly: OK. Do not use tools, inspect files, or run commands.` CPA used an OpenAI-compatible request with `max_tokens: 16`; agy used its ordinary agent runtime with its default generation settings, sandbox, and no automatic permission approval. This is not a controlled performance benchmark or an equal-context model-quality test. Both clients worked before the code change. The input-token discrepancy is evidence that identical user text does not produce an identical model context.

The initial instrumented official attempt failed before inference because the local observer had not allowed `www.googleapis.com`, which the CLI needed for user info. The allowlist was corrected before the successful run. That failure was an observer configuration error, not an upstream account restriction.

## Optional configuration

```yaml
oauth:
  providers:
    antigravity:
      advertise-http11-alpn: true
```

The option applies to transports constructed by the Antigravity executor, including its direct and proxy transport caches. The setting is included in the cache key, so switching it does not reuse a transport with the previous ALPN setting. The default preserves existing behavior. HTTP/2 stays disabled, certificate verification stays enabled, and request bodies, model selection, credentials, retries, and denial handling are not changed.

Independent SDK model-catalog clients still construct their own transport. The successful post-change capture contained one no-ALPN catalog connection followed by an inference connection advertising `http/1.1`. The option is therefore not a claim of provider-wide transport equality.

## Other observed or unmeasured differences

The official ClientHello included extension 65037, while CPA included extension 50. Their supported-group ordering differed. The observed cipher-suite lists and supported TLS versions matched. The opt-in setting changes only ALPN, not these other differences. Go 1.26 explicitly treats `CurvePreferences` as a set and selects its own ordering; merely reordering that slice cannot reproduce the observed wire ordering.

The observer forwards encrypted bytes unchanged. It does not install a CA, disable certificate verification, decrypt requests, or record tokens, cookies, request bodies, SNI values, TLS randoms, session IDs, tickets, or key shares. It records the explicitly allowed destination hostname, cipher/extension/group identifiers, and recognized ALPN protocols. Consequently, HTTP headers, JSON/protobuf bodies, tools, system instructions, request/session identifiers, endpoint paths, OAuth scopes, server-side account history, and the cause of a suspension remain unverified.

## Reproducing the observation

Use an existing account authorized for testing and a supported common model. Do not import production account pools or assume that a successful OAuth refresh proves inference eligibility.

```sh
python3 scripts/antigravity_tls_probe.py \
  --port 18443 \
  --allow-host www.googleapis.com \
  --allow-host oauth2.googleapis.com \
  --allow-host daily-cloudcode-pa.googleapis.com \
  --allow-host cloudcode-pa.googleapis.com \
  --allow-host aicode-pa.googleapis.com \
  --output /absolute/private/path/official-tls.jsonl
```

Set `HTTPS_PROXY=http://127.0.0.1:18443` for the official CLI process only. Run it in an empty directory using its normal sign-in and permission flow. Use a second observer port and a separate output file for CPA, setting that single test credential's `proxy_url` to the loopback observer. Restore the credential's previous proxy setting when finished. Only exact allowed hostnames on port 443 are forwarded; output files must be new and are created with mode 0600.

```sh
python3 -B -m unittest discover -s scripts -p 'test_*.py' -v
go test -count=1 ./internal/runtime/executor \
  -run '^TestAntigravity(ObservedCLIHTTP11ALPN|ALPNConfigChangeSeparatesCachedTransports)$'
go build -o /tmp/cli-proxy-api-alpn ./cmd/server
go test -p 4 -timeout=120s ./...
```

The new Go tests exercise actual TLS handshakes with a locally trusted test certificate, verify HTTP/1.1, preserve the caller's transport, and verify direct/proxy cache separation and reversal. The Python tests cover real ClientHello parsing, fragmented records, malformed input, unchanged tunnel bytes, and omission of sensitive values.

The baseline full Go suite passed. The first post-change full run failed only in `TestAntigravityColdStart_RefreshesExpiredTokenUsingAuthProxy`, during `TempDir` cleanup (`directory not empty`), not on its protocol assertions. The isolated test then passed, and the subsequent full-suite rerun passed: 114 packages with tests and 26 packages without tests. This transient cleanup failure is not silently counted as a passing initial run.

Official references: [CLI installation](https://antigravity.google/docs/getting-started/), [headless mode](https://antigravity.google/docs/cli/headless/), [FAQ and model limits](https://antigravity.google/docs/faq/).
