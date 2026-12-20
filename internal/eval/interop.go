package eval

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"go.yaml.in/yaml/v4"
)

// RagasRow is the current Ragas SingleTurnSample JSONL shape, checked 2026-12-20
// against https://docs.ragas.io/en/stable/references/evaluation_schema/.
type RagasRow struct {
	UserInput         string   `json:"user_input"`
	Reference         string   `json:"reference,omitempty"`
	ReferenceContexts []string `json:"reference_contexts,omitempty"`
	RetrievedContexts []string `json:"retrieved_contexts,omitempty"`
	Response          string   `json:"response,omitempty"`
}

// PromptfooFile is a subset of promptfoo test YAML, checked 2026-12-20.
type PromptfooFile struct {
	Tests []PromptfooTest `yaml:"tests"`
}

// PromptfooTest is one promptfoo case.
type PromptfooTest struct {
	Description string            `yaml:"description,omitempty"`
	Vars        map[string]string `yaml:"vars"`
	Assert      []PromptfooAssert `yaml:"assert,omitempty"`
}

// PromptfooAssert is a promptfoo assertion.
type PromptfooAssert struct {
	Type  string `yaml:"type"`
	Value string `yaml:"value,omitempty"`
}

// ExportRagas writes current Ragas JSONL using user_input/reference.
func ExportRagas(ds Dataset) []RagasRow {
	var rows []RagasRow
	for _, c := range ds.ReviewedOnly().Cases {
		rows = append(rows, RagasRow{
			UserInput:         c.Question,
			Reference:         strings.Join(c.Expect.MustContain, " "),
			ReferenceContexts: append([]string(nil), c.Expect.Sources...),
		})
	}
	return rows
}

// ImportRagas reads Ragas JSONL. Legacy question/ground_truth rows are accepted.
func ImportRagas(path string) (Dataset, error) {
	f, err := os.Open(path)
	if err != nil {
		return Dataset{}, err
	}
	defer func() { _ = f.Close() }()
	ds := Dataset{Version: 1, Name: "imported-ragas"}
	sc := bufio.NewScanner(f)
	i := 0
	falseVal := false
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var raw map[string]any
		if err := json.Unmarshal([]byte(line), &raw); err != nil {
			return Dataset{}, err
		}
		q, _ := raw["user_input"].(string)
		if q == "" {
			q, _ = raw["question"].(string)
		}
		ref, _ := raw["reference"].(string)
		if ref == "" {
			ref, _ = raw["ground_truth"].(string)
		}
		if q == "" {
			return Dataset{}, fmt.Errorf("ragas row missing user_input/question")
		}
		i++
		c := Case{ID: fmt.Sprintf("ragas-%d", i), Question: q, Answerable: true, Reviewed: &falseVal, Tags: []string{"imported", "ragas"}}
		if ref != "" {
			c.Expect.MustContain = []string{ref}
		}
		ds.Cases = append(ds.Cases, c)
	}
	return ds, sc.Err()
}

// ExportPromptfoo writes promptfoo tests with vars.question and contains asserts.
func ExportPromptfoo(ds Dataset) PromptfooFile {
	var out PromptfooFile
	for _, c := range ds.ReviewedOnly().Cases {
		t := PromptfooTest{Description: c.ID, Vars: map[string]string{"question": c.Question}}
		for _, m := range c.Expect.MustContain {
			t.Assert = append(t.Assert, PromptfooAssert{Type: "contains", Value: m})
		}
		out.Tests = append(out.Tests, t)
	}
	return out
}

// ImportPromptfoo reads promptfoo YAML tests.
func ImportPromptfoo(path string) (Dataset, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Dataset{}, err
	}
	var pf PromptfooFile
	if err := yaml.Load(b, &pf); err != nil {
		return Dataset{}, err
	}
	ds := Dataset{Version: 1, Name: "imported-promptfoo"}
	falseVal := false
	for i, t := range pf.Tests {
		q := t.Vars["question"]
		if q == "" {
			q = t.Vars["query"]
		}
		if q == "" {
			return Dataset{}, fmt.Errorf("promptfoo test %d missing vars.question", i)
		}
		c := Case{ID: t.Description, Question: q, Answerable: true, Reviewed: &falseVal, Tags: []string{"imported", "promptfoo"}}
		if c.ID == "" {
			c.ID = fmt.Sprintf("promptfoo-%d", i+1)
		}
		for _, a := range t.Assert {
			if a.Type == "contains" || a.Type == "icontains" {
				c.Expect.MustContain = append(c.Expect.MustContain, a.Value)
			}
		}
		ds.Cases = append(ds.Cases, c)
	}
	return ds, nil
}

// ExportRagasFromRun fills retrieved_contexts and response from a run artifact.
func ExportRagasFromRun(ds Dataset, run Run) []RagasRow {
	byID := map[string]CaseResult{}
	for _, c := range run.Cases {
		byID[c.ID] = c
	}
	var rows []RagasRow
	for _, c := range ds.ReviewedOnly().Cases {
		row := RagasRow{
			UserInput:         c.Question,
			Reference:         strings.Join(c.Expect.MustContain, " "),
			ReferenceContexts: append([]string(nil), c.Expect.Sources...),
		}
		if cr, ok := byID[c.ID]; ok {
			row.Response = cr.Answer
			for _, h := range cr.Hits {
				if h.Text != "" {
					row.RetrievedContexts = append(row.RetrievedContexts, h.Text)
				} else {
					row.RetrievedContexts = append(row.RetrievedContexts, h.Path+"#"+h.Anchor)
				}
			}
		}
		rows = append(rows, row)
	}
	return rows
}

// WriteRagasJSONL writes Ragas rows.
func WriteRagasJSONL(path string, rows []RagasRow) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	enc := json.NewEncoder(f)
	for _, row := range rows {
		if err := enc.Encode(row); err != nil {
			return err
		}
	}
	return nil
}

// WritePromptfoo writes promptfoo YAML tests.
func WritePromptfoo(path string, pf PromptfooFile) error {
	b, err := yaml.Dump(pf)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}
