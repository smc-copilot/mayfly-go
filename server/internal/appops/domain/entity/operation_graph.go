package entity

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"
)

type GraphStep struct {
	StepID    string   `json:"stepId"`
	PlanID    string   `json:"planId"`
	PlanHash  string   `json:"planHash"`
	DependsOn []string `json:"dependsOn"`
}
type OperationGraph struct {
	Steps []GraphStep `json:"steps"`
}

// CanonicalOperationGraph fixes each step's distinct plan and dependencies.
// It rejects ambiguous ordering, missing references and cyclic dependencies.
func CanonicalOperationGraph(input OperationGraph) ([]byte, string, error) {
	if len(input.Steps) == 0 || len(input.Steps) > 1000 {
		return nil, "", errors.New("invalid graph size")
	}
	steps := make([]GraphStep, len(input.Steps))
	ids := make(map[string]int, len(steps))
	plans := map[string]bool{}
	edgeCount := 0
	for i, step := range input.Steps {
		if step.StepID == "" || step.PlanID == "" || step.PlanHash == "" || strings.TrimSpace(step.StepID) != step.StepID || strings.TrimSpace(step.PlanID) != step.PlanID || strings.TrimSpace(step.PlanHash) != step.PlanHash || len(step.StepID) > 64 || len(step.PlanID) > 64 || len(step.PlanHash) > 64 || plans[step.PlanID] {
			return nil, "", errors.New("invalid graph step")
		}
		if _, ok := ids[step.StepID]; ok {
			return nil, "", errors.New("duplicate graph step")
		}
		ids[step.StepID] = i
		plans[step.PlanID] = true
		deps := append([]string{}, step.DependsOn...)
		sort.Strings(deps)
		edgeCount += len(deps)
		if edgeCount > 10000 {
			return nil, "", errors.New("too many graph dependencies")
		}
		for n, dep := range deps {
			if dep == "" || len(dep) > 64 || dep == step.StepID || (n > 0 && dep == deps[n-1]) {
				return nil, "", errors.New("invalid graph dependency")
			}
		}
		steps[i] = GraphStep{StepID: step.StepID, PlanID: step.PlanID, PlanHash: step.PlanHash, DependsOn: deps}
	}
	visiting := map[string]uint8{}
	var visit func(string) error
	visit = func(id string) error {
		idx, ok := ids[id]
		if !ok {
			return errors.New("missing graph dependency")
		}
		if visiting[id] == 1 {
			return errors.New("cyclic graph")
		}
		if visiting[id] == 2 {
			return nil
		}
		visiting[id] = 1
		for _, dep := range steps[idx].DependsOn {
			if err := visit(dep); err != nil {
				return err
			}
		}
		visiting[id] = 2
		return nil
	}
	for id := range ids {
		if err := visit(id); err != nil {
			return nil, "", err
		}
	}
	sort.Slice(steps, func(i, j int) bool { return steps[i].StepID < steps[j].StepID })
	encoded, err := json.Marshal(OperationGraph{Steps: steps})
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(encoded)
	return encoded, hex.EncodeToString(sum[:]), nil
}
