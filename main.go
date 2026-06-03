package main

import (
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"github.com/tiktoken-go/tokenizer"
	"gopkg.in/yaml.v3"
)

func main() {
	var filePath string
	flag.StringVar(&filePath, "file", "", "Path to a local CSV file to analyze")
	flag.Parse()

	var data []byte
	var err error
	var sourceName string

	if filePath != "" {
		// Read local file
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
	csvTokens := countTokens(csvText)

	records, err := mockDatabaseQuery(csvText)
	if err != nil {
		log.Fatalf("Error parsing CSV: %v", err)
	}

	// JSON Pretty
	jsonPrettyBytes, _ := json.MarshalIndent(records, "", "  ")
	jsonPrettyTokens := countTokens(string(jsonPrettyBytes))

	// YAML
	yamlBytes, _ := yaml.Marshal(records)
	yamlTokens := countTokens(string(yamlBytes))

	// Minified JSON
	jsonMinBytes, _ := json.Marshal(records)
	jsonMinTokens := countTokens(string(jsonMinBytes))

	// JSONL
	var jsonlBuilder strings.Builder
	for _, rec := range records {
		b, _ := json.Marshal(rec)
		jsonlBuilder.Write(b)
		jsonlBuilder.WriteString("\n")
	}
	jsonlTokens := countTokens(jsonlBuilder.String())

	fmt.Println("\n🚀 TOKEN BENCHMARK: JSON vs YAML vs CSV")
	fmt.Println("==================================================")
	fmt.Printf("Dataset: %d rows (%s)\n", len(records), sourceName)
	fmt.Printf("Model: GPT-4o / GPT-5 (o200k_base)\n\n")

	fmt.Printf("| Format         | Tokens   | Extra vs CSV      |\n")
	fmt.Printf("|----------------|----------|-------------------|\n")
	fmt.Printf("| JSON Pretty    | %-8d | +%d%%\n", jsonPrettyTokens, diff(csvTokens, jsonPrettyTokens))
	fmt.Printf("| YAML           | %-8d | +%d%%\n", yamlTokens, diff(csvTokens, yamlTokens))
	fmt.Printf("| JSON Minified  | %-8d | +%d%%\n", jsonMinTokens, diff(csvTokens, jsonMinTokens))
	fmt.Printf("| JSONL (Lines)  | %-8d | +%d%%\n", jsonlTokens, diff(csvTokens, jsonlTokens))
	fmt.Printf("| CSV (Compact)  | %-8d | REFERENCE\n", csvTokens)
	fmt.Println("==================================================")
}

func countTokens(text string) int {
	enc, err := tokenizer.Get(tokenizer.O200kBase)
	if err != nil {
		log.Fatal("Error loading tokenizer:", err)
	}
	ids, _, _ := enc.Encode(text)
	return len(ids)
}

// calculates the token overhead compared to CSV
func diff(base, current int) int {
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
