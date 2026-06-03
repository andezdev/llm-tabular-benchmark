# Token Benchmark: JSON vs CSV in MCP 🚀

This repository contains a benchmark written in Go that demonstrates the direct impact of data formatting on LLM input token costs.

Specifically, this script measures the difference in cost when returning tabular results (such as database records) from a **Model Context Protocol (MCP)** server in traditional formats (JSON/YAML) compared to flat compressed formats (CSV).

## The Problem

The MCP ecosystem (used by Cursor, Claude Desktop, etc.) tends to return database responses as JSON Arrays (`[{"id": 1, "name": "A"}, ...]`). 
For medium-sized tables, this means **repeating all column keys in every row**, injecting a brutal amount of "syntactic noise" into the prompt. This not only skyrockets the API bill (OpenAI/Anthropic) but also dilutes the model's attention and makes it lose context.

## What does this script do?

1. **Downloads a real dataset on the fly:** Extracts the list of the S&P 500 companies from a public Github repo to simulate a `SELECT *` from a real business database.
2. **Serialization:** Converts that tabular structure in memory to: Minified JSON, JSON Pretty, JSON Lines, YAML, and CSV.
3. **Tokenization:** Uses `github.com/tiktoken-go/tokenizer` to accurately measure how many tokens each format consumes.
4. **Benchmark:** Prints a comparative table demonstrating the exact % of savings.

## Expected Results

If you run the script, you will see results similar to these:

```text
Dataset: 503 rows (S&P 500 Companies)
Model: GPT-4o / GPT-5 (o200k_base)

| Format         | Tokens   | Extra vs CSV      |
|----------------|----------|-------------------|
| JSON Pretty    | 45109    | +165%
| YAML           | 34772    | +104%
| JSON Minified  | 31085    | +82%
| JSONL (Lines)  | 31585    | +85%
| CSV (Compact)  | 17016    | REFERENCE
```

Using compact CSV can save you over **80% of tokens** compared to minified JSON, and up to **165%** compared to standard JSON Pretty, while also improving the LLM's reasoning precision by eliminating syntactic noise.

## How to run it

To test it, you need to have [Go installed](https://go.dev/dl/).

You can run the benchmark with the default dataset (S&P 500) simply by:

```bash
git clone <your_repository_url>
cd llm-tabular-benchmark
go run main.go
```

### Using a local file

If you want to test the impact of the formats with your own data, you can pass the path to any local CSV file using the `-file` flag:

```bash
go run main.go -file my_export.csv
```