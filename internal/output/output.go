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

// Each analyzer result is either a list of diagnostics or an error object.
func decodeResult(result json.RawMessage) ([]diagnostic, string, error) {
	var findings []diagnostic
	err := json.Unmarshal(result, &findings)
	if err == nil {
		return findings, "", nil
	}
	var failure struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(result, &failure); err == nil && failure.Error != "" {
		return nil, failure.Error, nil
	}
	return nil, "", err
}

// PrintJSONOutput writes the merged tree and counts only the last result for
// each package and analyzer.
func PrintJSONOutput(writer io.Writer, data []byte) (diagnostics, analysisErrors int, _ error) {
	tree, err := decodeJSONTrees(data)
	if err != nil {
		return 0, 0, err
	}
	for packageID, analyses := range tree {
		for analyzer, result := range analyses {
			findings, failure, err := decodeResult(result)
			if err != nil {
				return diagnostics, analysisErrors, fmt.Errorf("decode %s/%s: %w", packageID, analyzer, err)
			}
			diagnostics += len(findings)
			if failure != "" {
				analysisErrors++
			}
		}
	}
	// Preserve fields that aren't needed for text output, such as suggested fixes.
	encoder := json.NewEncoder(writer)
	encoder.SetIndent("", "\t")
	return diagnostics, analysisErrors, encoder.Encode(tree)
}

// PrintTextOutput writes the merged results in deterministic order and returns
// separate counts of diagnostics and analysis errors.
func PrintTextOutput(writer io.Writer, data []byte) (diagnostics, analysisErrors int, _ error) {
	tree, err := decodeJSONTrees(data)
	if err != nil {
		return 0, 0, err
	}

	packages := sortedKeys(tree)
	for _, packageID := range packages {
		analyses := tree[packageID]
		analyzers := sortedKeys(analyses)
		for _, analyzer := range analyzers {
			findings, failure, err := decodeResult(analyses[analyzer])
			if err != nil {
				return diagnostics, analysisErrors, fmt.Errorf("decode %s/%s: %w", packageID, analyzer, err)
			}
			if failure != "" {
				_, _ = fmt.Fprintf(writer, "%s: %s: %s\n", packageID, analyzer, failure)
				analysisErrors++
				continue
			}

			sort.SliceStable(findings, func(i, j int) bool {
				if findings[i].Posn != findings[j].Posn {
					return findings[i].Posn < findings[j].Posn
				}
				return findings[i].Message < findings[j].Message
			})
			for _, finding := range findings {
				_, _ = fmt.Fprintf(writer, "%s: %s (%s)\n", finding.Posn, finding.Message, analyzer)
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
