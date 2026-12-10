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

## Open-Core Boundary with `ledeshook.dev`

- **Open-source & 100% offline (`ledeslint`, Apache-2.0):**
  - Dialect detection (`1998B`, `98BI`, `98BI V2`, `XML 2.0`, `XML 2.1`) and XML `<!DOCTYPE>`/`<!ENTITY>` firewall (`pkg/frame`).
  - Exact `int64`/`math/big.Int` fixed-point decimal math (`ParseScaledE4`, `ParseScaledE6`, `CalcLineTotalMinor`, `CalcTaxMinor`), ISO 4217 minor scales, and `half_up`/`half_even` rounding.
  - BOM stripping, Windows-1252 mojibake transliteration, fixed-column stray-pipe isolation, and lossless dialect formatting.
  - UTBMS task/activity/expense dictionary (`pkg/utbms`), fee/expense cross-contamination checks, and privilege-safe deterministic redaction (`pkg/redact`).
  - Local `ledeslint mcp` stdio JSON-RPC 2.0 server and `ledesconform --offline` golden fixture suite.
- **Hosted SaaS API (`ledeshook.dev`, `--api` commands):**
  - Portal-specific Outside Counsel Guidelines (OCG) enforcement profiles (`legaltracker`, `counsellink`, `tymetrix360`, `brightflag`), managed API keys, spend-cap enforcement (`X-Spend-Cap-USD`), `@in.ledeshook.dev` zero-disk SMTP-to-webhook intake, and hosted `/v1/parse`, `/v1/generate`, `/v1/convert` endpoints.
  - **Pricing:** `$0/mo` Sandbox (50 units/mo); `$19/mo` or `$190/yr` Metered Pro (500 units/mo incl. + `$0.04 -> $0.02 -> $0.01`); `$149/mo` Platform/OEM (10,000 units/mo incl.) — all paid plans include unrestricted multi-tenant SaaS & OEM embedding (`$0/yr` royalties).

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
