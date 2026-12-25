# ledeslint

Zero-dependency LEDES 1998B / 98BI / 98BI V2 / XML 2.0 / XML 2.1 diagnostic CLI, deterministic `int64`/`math/big.Int` framing kernel (`pkg/frame`), UTBMS dictionary & cross-contamination linter (`pkg/utbms`), privilege-safe redactor (`pkg/redact`), local stdio MCP server, and golden protocol conformance suite (`conformance` + `ledesconform`).

Zero third-party dependencies. Zero `float32`/`float64` arithmetic anywhere in non-test Go code (enforced by `nofloat_test.go`).

**[ledeshook.dev](https://ledeshook.dev)** (Pre-Flight Inspector) · **[LEDES & UTBMS Docs](https://ledeshook.dev/docs)** · **[LLMs.txt](https://ledeshook.dev/llms.txt)**

## Install

```bash
brew install dnoe/tap/ledeslint
# or
go install github.com/dnoe/ledeslint/cmd/ledeslint@latest
go install github.com/dnoe/ledeslint/cmd/ledesconform@latest
```

## GitHub Action (Offline CI/CD)

Validate LEDES 1998B, 98BI, 98BI V2, and XML 2.0/2.1 invoices directly in GitHub Actions — **100% offline** in your runner with zero API keys and zero data egress:

```yaml
- name: Validate LEDES invoices
  uses: dnoe/ledeslint@v0
  with:
    files: |
      invoices/*.txt
      invoices/*.xml
    profile: legaltracker
    strict-utbms: "true"
```

| Input | Required | Default | Description |
| --- | --- | --- | --- |
| `files` | Yes | — | Newline- or space-separated file paths, directories, or globs |
| `profile` | No | `""` | Optional portal OCG profile (`standard`, `legaltracker`, `counsellink`, `tymetrix360`, `brightflag`, `simplelegal`, `onit`, `collaborati`, `legalx`) |
| `rounding` | No | `""` | Optional rounding mode (`half_up` or `half_even`) |
| `strict-utbms` | No | `"false"` | Require UTBMS task/activity/expense codes on all fee/expense lines |
| `extra-args` | No | `""` | Additional flags passed to `ledeslint check` (e.g. `--repair mojibake,pipes`) |
| `version` | No | `"latest"` | Release tag to install (or `source` to build from the action checkout) |

The action emits inline PR file/line annotations (`::error` / `::warning`), writes a Markdown table to the GitHub Actions job summary, and exposes `checked` and `failed` outputs.

## Subcommands (`ledeslint`)

```bash
# Parse byte-0 dialect (1998B, 98BI, 98BI V2, XML 2.0, XML 2.1), enforce XML DTD/ENTITY firewall,
# verify exact int64/big.Int line and header math, date bounds, and UTBMS fee/expense alignment
ledeslint check invoice.txt
ledeslint check --json --strict-utbms --repair mojibake,pipes dirty_invoice.txt

# Pretty-print, repair mojibake/stray-pipes, or convert between LEDES dialects
ledeslint fmt --repair all --target 98bi_v2 invoice.txt -o clean_98bi_v2.txt
ledeslint fmt --target xml21 invoice.txt -o invoice.xml

# Offline dictionary lookup for UTBMS task/activity/expense codes, timekeeper classes, and diagnostics
ledeslint explain L310
ledeslint explain ERR_UTBMS_TYPE_MISMATCH
ledeslint explain --json A103

# Privilege-safe deterministic redactor preserving math, UTBMS codes, dates, clause boundaries, and (0.x) sub-times
ledeslint redact --salt my-fixture-salt invoice.txt -o safe_fixture.txt

# Hosted ledeshook.dev API bridge (optional; requires LEDESHOOK_API_KEY)
export LEDESHOOK_API_KEY="lds_test_..."
ledeslint parse --api --profile legaltracker --repair mojibake,pipes invoice.txt
ledeslint generate --api --target xml21 --profile legaltracker invoice.json
ledeslint convert --api --target 98bi_v2 --profile standard invoice.txt

# Model Context Protocol (stdio JSON-RPC 2.0) server for coding agents
# Exposes tools: ledes_check, ledes_explain, ledes_redact, ledes_fmt
ledeslint mcp
```

## Protocol Conformance Suite (`ledesconform` & `conformance`)

The `github.com/dnoe/ledeslint/conformance` package embeds golden LEDES 1998B, 98BI V2 (EUR + VAT), XML 2.1, float-drift, UTBMS mismatch, Windows-1252 mojibake, stray-pipe, and XML DTD-bomb fixtures under `conformance/testdata/`.

1. **Offline conformance (zero network calls, validates `pkg/frame`, `pkg/utbms`, and `pkg/redact`):**

```bash
ledesconform --offline
ledesconform --offline --format json
```

2. **Live server conformance (`ledeshook.dev` / `api.ledeshook.dev` or staging):**

```bash
# Zero-auth public discovery, fail-closed 403 (/varz, /statusz), 401 auth gates, & /v1/demo/inspect checks
ledesconform --base-url https://api.ledeshook.dev --web-url https://ledeshook.dev --profile public

# Full authenticated conformance (negative, parse, generate, convert)
export LEDESHOOK_API_KEY="lds_test_..."
ledesconform --base-url https://api.ledeshook.dev --profile all --require-auth
```

## Free Local CLI & GitHub Action (`ledeslint`) vs. Hosted API (`ledeshook.dev`)

- **Open-source & 100% offline (`ledeslint` CLI, GitHub Action & MCP server):**
  - Dialect detection (`1998B`, `98BI`, `98BI V2`, `XML 2.0`, `XML 2.1`, `XML 2.2`) and XML `<!DOCTYPE>`/`<!ENTITY>` firewall (`pkg/frame`).
  - Exact `int64`/`math/big.Int` fixed-point decimal math (`ParseScaledE4`, `ParseScaledE6`, `CalcLineTotalMinor`, `CalcTaxMinor`), ISO 4217 minor scales, and `half_up`/`half_even` rounding.
  - BOM stripping, Windows-1252 mojibake transliteration, fixed-column stray-pipe isolation, and lossless dialect formatting.
  - UTBMS task/activity/expense dictionary (`pkg/utbms`), fee/expense cross-contamination checks, and privilege-safe deterministic redaction (`pkg/redact`).
  - Offline CI/CD via `dnoe/ledeslint@v0`, local `ledeslint mcp` stdio JSON-RPC 2.0 server, and `ledesconform --offline` golden fixture suite.
- **Hosted SaaS API ([`ledeshook.dev`](https://ledeshook.dev), `--api` commands):**
  - Portal-specific Outside Counsel Guidelines (OCG) enforcement profiles (`legaltracker`, `counsellink`, `tymetrix360`, `brightflag`, `simplelegal`, `onit`, `collaborati`, `legalx`), managed API keys, spend-cap enforcement (`X-Spend-Cap-USD`), `@in.ledeshook.dev` zero-disk SMTP-to-webhook intake, and hosted `/v1/parse`, `/v1/generate`, `/v1/convert`, `/v1/autofix` endpoints.
  - **Pricing:** `$0/mo` Sandbox (50 units/mo); `$49/mo` or `$490/yr` Metered Pro (500 units/mo incl. + `$0.04 -> $0.02 -> $0.01`, single-organization commercial use); `$249/mo` or `$2,490/yr` Platform/OEM (10,000 units/mo incl. + multi-tenant SaaS & OEM white-label embedding, `$0/yr` royalties). See [ledeshook.dev/terms](https://ledeshook.dev/terms) for full licensing terms.

## LEDES & Portal Reference Guides (`ledeshook.dev/docs`)

- [LEDESHook vs. Custom LEDES Parsers & Legacy E-Billing Portals](https://ledeshook.dev/docs/ledeshook-vs-custom-ledes-parsers-ebilling-portals)

- [LEDES 1998B Format Specification (24 Columns & `[]` Framing)](https://ledeshook.dev/docs/ledes-1998b-specification)
- [LEDES 98BI V2 International VAT/GST Guide (52 Columns)](https://ledeshook.dev/docs/ledes-98bi-v2-international-vat)
- [LEDES XML 2.0 / 2.1 Guide & DTD Security Firewall](https://ledeshook.dev/docs/ledes-xml-2-1-guide)
- [Thomson Reuters Legal Tracker Rejection Codes](https://ledeshook.dev/docs/legal-tracker-rejection-codes)
- [UTBMS Litigation Task Codes (`L100–L500`) Reference](https://ledeshook.dev/docs/utbms-litigation-codes-l100-l500)
- [Privilege-Safe LEDES Redaction CLI & MCP Workflow](https://ledeshook.dev/docs/privilege-safe-ledes-redaction-cli)
- [Complete LEDES Docs Index](https://ledeshook.dev/docs) · [LLMs.txt](https://ledeshook.dev/llms.txt)

## Exit Codes (`ledeslint`)

- `0`: Valid LEDES payload or command succeeded.
- `1`: Structural, math, encoding, stray-pipe, UTBMS, date-period, or XML DTD error detected.
- `2`: CLI usage or I/O error.
- `3`: API spend cap reached (`429`) or invalid/missing API key (`401`).

## Composable Webhook Pipeline & Related Tools

When pairing `ledeshook.dev` webhooks with downstream billing or ERP systems, you can compose optional [isomerica.net](https://isomerica.net) pipeline mix-ins:

- **Webhook Pipeline Mix-Ins:** [sievehook.dev](https://sievehook.dev) / [`sievelint`](https://github.com/dnoe/sievelint) (exact-decimal filtering, deduplication & HMAC verification) · [maphook.dev](https://maphook.dev) / [`maplint`](https://github.com/dnoe/maplint) (deterministic JSON field mapping) · [spoolhook.dev](https://spoolhook.dev) / [`spoolctl`](https://github.com/dnoe/spoolctl) (durable buffering, rate-limited drain & DLQ replay)
- **Commerce & EDI:** [x12hook.dev](https://x12hook.dev) / [`x12lint`](https://github.com/dnoe/x12lint) (ANSI X12) · [edifacthook.dev](https://edifacthook.dev) / [`edifactlint`](https://github.com/dnoe/edifactlint) (UN/EDIFACT) · [cxmlhook.dev](https://cxmlhook.dev) / [`cxmllint`](https://github.com/dnoe/cxmllint) (cXML) · [zughook.dev](https://zughook.dev) (ZUGFeRD/Factur-X) · [as2hook.dev](https://as2hook.dev) (AS2)
- **Logistics, Fleet & Hardware:** [cargohook.dev](https://cargohook.dev) / [`cargolint`](https://github.com/dnoe/cargolint) (IATA Cargo-IMP/XML) · [ocpphook.dev](https://ocpphook.dev) / [`ocpplint`](https://github.com/dnoe/ocpplint) (OCPP EV charging) · [gpshook.dev](https://gpshook.dev) / [`gpslint`](https://github.com/dnoe/gpslint) (GPS telematics) · [xerhook.dev](https://xerhook.dev) / [`xerlint`](https://github.com/dnoe/xerlint) (Primavera P6 XER)
