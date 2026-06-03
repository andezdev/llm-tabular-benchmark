# Token & Cost Benchmark: JSON vs CSV in MCP 🚀

This repository contains an empirical benchmark written in Go that demonstrates the direct impact of data formatting on LLM input token consumption and API billing.

Specifically, this script measures the difference in cost when returning tabular results (such as database records) from a **Model Context Protocol (MCP)** server in traditional formats (JSON/YAML) compared to flat compressed formats (CSV).

## The Problem

The MCP ecosystem (used by Cursor, Claude Desktop, etc.) tends to return database responses as JSON Arrays (`[{"id": 1, "name": "A"}, ...]`). 
For medium-sized tables, this means **repeating all column keys in every row**, injecting a brutal amount of "syntactic noise" into the prompt. This not only skyrockets the API bill but also dilutes the model's attention.

## What does this script do?

1. **Downloads a real dataset on the fly:** Extracts the list of the S&P 500 companies from a public Github repo to simulate a `SELECT *` from a real database.
2. **Serialization:** Converts that tabular structure in memory to: JSON Pretty, YAML, JSON Lines, JSON Minified, and CSV.
3. **Tokenization:** Uses model-specific tokenizers (`o200k_base` for Gemini/OpenAI, `cl100k_base` for Anthropic) or calls the official Anthropic API to measure precise token usage.
4. **USD Costing:** Embeds a dynamic `pricing.json` file to calculate the exact input cost per million tokens for each model.
5. **Benchmark Table:** Prints a single unified comparative table demonstrating the exact token usage, USD cost, and % of savings.

## Expected Results

If you run the script, you will see a unified output table similar to this:

```text
🚀 LLM TABULAR BENCHMARK: FORMATS & COST COMPARISON
====================================================================================================================================
Dataset: 503 rows (S&P 500 Companies)
Pricing Data Updated: 2026-06-03
ℹ️  Anthropic token counts will be estimated using cl100k_base locally.
====================================================================================================================================
| Format          | Claude Opus 4.8              | Claude Opus 4.6              | Gemini 3.1 Pro               | GPT-5.3 Codex                |
|-----------------|------------------------------|------------------------------|------------------------------|------------------------------|
| JSON Pretty     | 69791 ($0.3490) [+158%]      | 53942 ($0.2697) [+188%]      | 45109 ($0.0902) [+165%]      | 45109 ($0.0789) [+165%]      |
| YAML            | 56587 ($0.2829) [+109%]      | 40827 ($0.2041) [+118%]      | 34772 ($0.0695) [+104%]      | 34772 ($0.0609) [+104%]      |
| JSONL (Lines)   | 56709 ($0.2835) [+110%]      | 35919 ($0.1796) [+91%]       | 31585 ($0.0632) [+85%]       | 31585 ($0.0553) [+85%]       |
| JSON Minified   | 56209 ($0.2810) [+108%]      | 35419 ($0.1771) [+89%]       | 31085 ($0.0622) [+82%]       | 31085 ($0.0544) [+82%]       |
| CSV (Compact)   | 26994 ($0.1350) [REF]        | 18710 ($0.0935) [REF]        | 17016 ($0.0340) [REF]        | 17016 ($0.0298) [REF]        |
|-----------------|------------------------------|------------------------------|------------------------------|------------------------------|
Token calculation methods:
 - Claude Opus 4.8: exact via Anthropic API (Rate: $5.00/MTok)
 - Claude Opus 4.6: exact via Anthropic API (Rate: $5.00/MTok)
 - Gemini 3.1 Pro: local (o200k_base) (Rate: $2.00/MTok)
 - GPT-5.3 Codex: local (o200k_base) (Rate: $1.75/MTok)
====================================================================================================================================
```

Using compact CSV saves you over **80% of token consumption** and USD cost compared to minified JSON, and up to **165%** compared to standard JSON Pretty, while preserving 100% of the structured context.

## How to run it

To test it, you need to have [Go installed](https://go.dev/dl/).

```bash
git clone <your_repository_url>
cd llm-tabular-benchmark
go run main.go
```

### CLI Options & Flags

- **`-file <path>`**: Run the analysis using your own local CSV file instead of the default S&P 500 dataset:
  ```bash
  go run main.go -file my_export.csv
  ```
- **`-pricing <path>`**: Supply a custom pricing JSON file to override the default rate card (useful for custom enterprise contracts or discount structures).
- **`-anthropic`**: Call the official Anthropic API's `count_tokens` endpoint to get exact Claude token counts rather than local approximations (requires setting the `ANTHROPIC_API_KEY` environment variable).