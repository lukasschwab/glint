// Package output merges and formats JSON results from analysis runs.
package output

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"sort"
)

type diagnostic struct {
	Category string `json:"category,omitempty"`
	Posn     string `json:"posn"`
	End      string `json:"end"`
	Message  string `json:"message"`
	Related  []struct {
		Posn    string `json:"posn"`
		Message string `json:"message"`
	} `json:"related,omitempty"`
}

type jsonTree map[string]map[string]json.RawMessage

func decodeJSONTrees(data []byte) (jsonTree, error) {
	merged := make(jsonTree)
	decoder := json.NewDecoder(bytes.NewReader(data))
	for {
		var tree jsonTree
		if err := decoder.Decode(&tree); err != nil {
			if err == io.EOF {
				break
			}
			return nil, err
		}
		for packageID, analyses := range tree {
			if merged[packageID] == nil {
				merged[packageID] = make(map[string]json.RawMessage)
			}
			maps.Copy(merged[packageID], analyses)
		}
	}
	return merged, nil
}

// MergeAndFormatJSON combines successive JSON trees into one indented tree.
// For each package and analyzer, the last result wins.
func MergeAndFormatJSON(data []byte) ([]byte, error) {
	tree, err := decodeJSONTrees(data)
	if err != nil {
		return nil, err
	}
	formatted, err := json.MarshalIndent(tree, "", "\t")
	if err != nil {
		return nil, err
	}
	return append(formatted, '\n'), nil
}

// PrintTextOutput writes the merged results in deterministic order and returns
// separate counts of diagnostics and analysis errors. If showAnalyzer is set,
// each primary diagnostic ends with the analyzer name in parentheses.
func PrintTextOutput(writer io.Writer, data []byte, showAnalyzer bool) (diagnostics, analysisErrors int, _ error) {
	tree, err := decodeJSONTrees(data)
	if err != nil {
		return 0, 0, err
	}

	packages := sortedKeys(tree)
	for _, packageID := range packages {
		analyses := tree[packageID]
		analyzers := sortedKeys(analyses)
		for _, analyzer := range analyzers {
			result := analyses[analyzer]
			var failure struct {
				Error string `json:"error"`
			}
			if err := json.Unmarshal(result, &failure); err == nil && failure.Error != "" {
				_, _ = fmt.Fprintf(writer, "%s: %s: %s\n", packageID, analyzer, failure.Error)
				analysisErrors++
				continue
			}

			var findings []diagnostic
			if err := json.Unmarshal(result, &findings); err != nil {
				return diagnostics, analysisErrors, fmt.Errorf("decode %s/%s: %w", packageID, analyzer, err)
			}
			sort.SliceStable(findings, func(i, j int) bool {
				if findings[i].Posn != findings[j].Posn {
					return findings[i].Posn < findings[j].Posn
				}
				return findings[i].Message < findings[j].Message
			})
			var suffix string
			if showAnalyzer {
				suffix = " (" + analyzer + ")"
			}
			for _, finding := range findings {
				_, _ = fmt.Fprintf(writer, "%s: %s%s\n", finding.Posn, finding.Message, suffix)
				for _, related := range finding.Related {
					_, _ = fmt.Fprintf(writer, "%s: \t%s\n", related.Posn, related.Message)
				}
				diagnostics++
			}
		}
	}
	return diagnostics, analysisErrors, nil
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
