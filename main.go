package main

import (
	"context"
	_ "embed"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
	"github.com/tiktoken-go/tokenizer"
	"gopkg.in/yaml.v3"
)

var defaultPricingJSON []byte

type ModelPricing struct {
	Name          string  `json:"name"`
	Provider      string  `json:"provider"`
	Encoding      string  `json:"encoding"`
	InputPerMTok  float64 `json:"input_per_mtok"`
	OutputPerMTok float64 `json:"output_per_mtok"`
}

type PricingFile struct {
	LastUpdated string         `json:"last_updated"`
	Models      []ModelPricing `json:"models"`
}

func main() {
	var filePath string
	var pricingPath string
	var useAnthropic bool

	flag.StringVar(&filePath, "file", "", "Path to a local CSV file to analyze")
	flag.StringVar(&pricingPath, "pricing", "", "Path to a custom pricing JSON file")
	flag.BoolVar(&useAnthropic, "anthropic", false, "Use official Anthropic API to count Claude tokens (requires ANTHROPIC_API_KEY)")
	flag.Parse()

	var pricingBytes []byte
	var err error
	if pricingPath != "" {
		pricingBytes, err = os.ReadFile(pricingPath)
		if err != nil {
			log.Fatalf("Error reading custom pricing file: %v", err)
		}
	} else {
		pricingBytes = defaultPricingJSON
	}

	var pricing PricingFile
	if err = json.Unmarshal(pricingBytes, &pricing); err != nil {
		log.Fatalf("Error parsing pricing JSON: %v", err)
	}

	// Read CSV data
	var data []byte
	var sourceName string

	if filePath != "" {
		data, err = os.ReadFile(filePath)
		if err != nil {
			log.Fatalf("Error reading local file: %v", err)
		}
		sourceName = filePath
	} else {
		// Default dataset (S&P 500)
		url := "https://raw.githubusercontent.com/datasets/s-and-p-500-companies/master/data/constituents.csv"
		resp, err := http.Get(url)
		if err != nil {
			log.Fatalf("Error downloading CSV: %v", err)
		}
		defer resp.Body.Close()

		data, err = io.ReadAll(resp.Body)
		if err != nil {
			log.Fatalf("Error reading HTTP response: %v", err)
		}
		sourceName = "S&P 500 Companies"
	}

	csvText := string(data)
	records, err := mockDatabaseQuery(csvText)
	if err != nil {
		log.Fatalf("Error parsing CSV: %v", err)
	}

	// Format dataset in memory
	formats := make(map[string]string)
	formats["CSV (Compact)"] = csvText

	// JSON Pretty
	jsonPrettyBytes, _ := json.MarshalIndent(records, "", "  ")
	formats["JSON Pretty"] = string(jsonPrettyBytes)

	// YAML
	yamlBytes, _ := yaml.Marshal(records)
	formats["YAML"] = string(yamlBytes)

	// Minified JSON
	jsonMinBytes, _ := json.Marshal(records)
	formats["JSON Minified"] = string(jsonMinBytes)

	// JSONL
	var jsonlBuilder strings.Builder
	for _, rec := range records {
		b, _ := json.Marshal(rec)
		jsonlBuilder.Write(b)
		jsonlBuilder.WriteString("\n")
	}
	formats["JSONL (Lines)"] = jsonlBuilder.String()

	fmt.Println("\n🚀 LLM TABULAR BENCHMARK: FORMATS & COST COMPARISON")
	fmt.Println("====================================================================================================================================")
	fmt.Printf("Dataset: %d rows (%s)\n", len(records), sourceName)
	fmt.Printf("Pricing Data Updated: %s\n", pricing.LastUpdated)
	if useAnthropic {
		if os.Getenv("ANTHROPIC_API_KEY") == "" {
			fmt.Println("⚠️  Warning: -anthropic flag set but ANTHROPIC_API_KEY is empty. Falling back to local estimations.")
		} else {
			fmt.Println("ℹ️  Anthropic token counts will be fetched using official API (exact).")
		}
	} else {
		fmt.Println("ℹ️  Anthropic token counts will be estimated using cl100k_base locally.")
	}
	fmt.Println("====================================================================================================================================")

	ctx := context.Background()
	formatOrder := []string{"JSON Pretty", "YAML", "JSONL (Lines)", "JSON Minified", "CSV (Compact)"}

	// Calculate reference token counts for CSV per model
	csvTokensMap := make(map[string]int)
	csvMethodMap := make(map[string]string)
	for _, model := range pricing.Models {
		toks, method := getTokens(ctx, formats["CSV (Compact)"], model, useAnthropic)
		csvTokensMap[model.Name] = toks
		csvMethodMap[model.Name] = method
	}

	headerBuilder := strings.Builder{}
	headerBuilder.WriteString("| ")
	headerBuilder.WriteString(fmt.Sprintf("%-15s |", "Format"))
	for _, model := range pricing.Models {
		headerBuilder.WriteString(fmt.Sprintf(" %-28s |", model.Name))
	}
	headerBuilder.WriteString("\n")

	dividerBuilder := strings.Builder{}
	dividerBuilder.WriteString("|-----------------|")
	for range pricing.Models {
		dividerBuilder.WriteString("------------------------------|")
	}
	dividerBuilder.WriteString("\n")

	fmt.Print(headerBuilder.String())
	fmt.Print(dividerBuilder.String())

	// print format rows
	for _, formatName := range formatOrder {
		rowBuilder := strings.Builder{}
		rowBuilder.WriteString("| ")
		rowBuilder.WriteString(fmt.Sprintf("%-15s |", formatName))

		for _, model := range pricing.Models {
			var tokens int
			if formatName == "CSV (Compact)" {
				tokens = csvTokensMap[model.Name]
			} else {
				tokens, _ = getTokens(ctx, formats[formatName], model, useAnthropic)
			}

			cost := costUSD(tokens, model.InputPerMTok)
			var cell string
			if formatName == "CSV (Compact)" {
				cell = fmt.Sprintf("%d ($%.4f) [REF]", tokens, cost)
			} else {
				overhead := diff(csvTokensMap[model.Name], tokens)
				cell = fmt.Sprintf("%d ($%.4f) [+%d%%]", tokens, cost, overhead)
			}

			rowBuilder.WriteString(fmt.Sprintf(" %-28s |", cell))
		}
		rowBuilder.WriteString("\n")
		fmt.Print(rowBuilder.String())
	}

	fmt.Print(dividerBuilder.String())
	fmt.Println("Token calculation methods:")
	for _, model := range pricing.Models {
		fmt.Printf(" - %s: %s\n", model.Name, csvMethodMap[model.Name])
	}
	fmt.Println("====================================================================================================================================")
}

func costUSD(tokens int, pricePerMTok float64) float64 {
	return float64(tokens) * pricePerMTok / 1000000.0
}

func countTokensLocal(text string, encodingName string) (int, error) {
	var encTok tokenizer.Encoding
	switch encodingName {
	case "cl100k_base":
		encTok = tokenizer.Cl100kBase
	case "o200k_base":
		encTok = tokenizer.O200kBase
	default:
		encTok = tokenizer.O200kBase
	}
	enc, err := tokenizer.Get(encTok)
	if err != nil {
		return 0, err
	}
	ids, _, err := enc.Encode(text)
	if err != nil {
		return 0, err
	}
	return len(ids), nil
}

func countTokensAnthropic(ctx context.Context, text string, modelName string) (int, error) {
	apiKey := os.Getenv("ANTHROPIC_API_KEY")
	if apiKey == "" {
		return 0, fmt.Errorf("ANTHROPIC_API_KEY environment variable not set")
	}

	client := anthropic.NewClient(
		option.WithAPIKey(apiKey),
	)

	res, err := client.Messages.CountTokens(ctx, anthropic.MessageCountTokensParams{
		Model: anthropic.Model(modelName),
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(text)),
		},
	})
	if err != nil {
		return 0, err
	}
	return int(res.InputTokens), nil
}

func getAnthropicModelID(modelName string) string {
	switch modelName {
	case "Claude Opus 4.8":
		return anthropic.ModelClaudeOpus4_8
	case "Claude Opus 4.6":
		return anthropic.ModelClaudeOpus4_6
	default:
		return anthropic.ModelClaudeOpus4_6
	}
}

func getTokens(ctx context.Context, text string, m ModelPricing, useAnthropicAPI bool) (int, string) {
	if m.Encoding == "anthropic_api" {
		if useAnthropicAPI && os.Getenv("ANTHROPIC_API_KEY") != "" {
			modelID := getAnthropicModelID(m.Name)
			tokens, err := countTokensAnthropic(ctx, text, modelID)
			if err == nil {
				return tokens, "exact via Anthropic API"
			}
		}
		tokens, _ := countTokensLocal(text, "cl100k_base")
		return tokens, "estimated locally (cl100k_base)"
	}

	tokens, _ := countTokensLocal(text, m.Encoding)
	return tokens, fmt.Sprintf("local (%s)", m.Encoding)
}

func diff(base, current int) int {
	if base == 0 {
		return 0
	}
	return int((float64(current-base) / float64(base)) * 100)
}

func mockDatabaseQuery(content string) ([]map[string]string, error) {
	reader := csv.NewReader(strings.NewReader(content))
	lines, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}

	if len(lines) == 0 {
		return nil, nil
	}

	headers := lines[0]
	var records []map[string]string

	for _, line := range lines[1:] {
		record := make(map[string]string)
		for i, header := range headers {
			if i < len(line) {
				record[header] = line[i]
			}
		}
		records = append(records, record)
	}
	return records, nil
}
