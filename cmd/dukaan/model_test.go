package main

import (
	"testing"

	"github.com/dhananjay6561/kaya-dukaan/internal/agent"
	"github.com/dhananjay6561/kaya-dukaan/internal/groq"
	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
)

func TestWithGroqTheBuiltInParserReadsFirst(t *testing.T) {
	ag := &agent.Agent{Fallback: nlu.Rules{}}
	useModel(ag, groq.New("test-key", "whisper-large-v3-turbo", "test-model"))
	if !ag.RulesFirst || ag.Parser == nil || ag.Parser.Name() != nlu.EngineLLM || ag.Translate == nil {
		t.Fatalf("rules first %v, parser %v, translate %v", ag.RulesFirst, ag.Parser, ag.Translate)
	}
}
