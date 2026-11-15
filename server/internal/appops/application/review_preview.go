package application

import (
	"bytes"
	"encoding/json"
	"errors"
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/entity"
)

type ReviewFieldClass string

func ValidateReviewMetadata(plan entity.OperationPlan, review string) error {
	if plan.GraphDigest != "" {
		var graph struct {
			ReviewFormat string            `json:"reviewFormat"`
			GraphDigest  string            `json:"graphDigest"`
			Steps        []json.RawMessage `json:"steps"`
		}
		if err := json.Unmarshal([]byte(review), &graph); err != nil || graph.ReviewFormat != "graph-v1" || graph.GraphDigest != plan.GraphDigest || len(graph.Steps) == 0 {
			return errors.New("graph review metadata mismatch")
		}
		return nil
	}
	var value struct {
		ReviewFormat     string `json:"reviewFormat"`
		InstanceID       uint64 `json:"instanceId"`
		Action           string `json:"action"`
		OperationVersion string `json:"operationVersion"`
		AdapterVersion   string `json:"adapterVersion"`
		Risk             string `json:"risk"`
		TemplateID       uint64 `json:"templateId"`
		TemplateVersion  string `json:"templateVersion"`
		TemplateDigest   string `json:"templateDigest"`
		TemplateStepID   string `json:"templateStepId"`
	}
	if err := json.Unmarshal([]byte(review), &value); err != nil {
		return errors.New("invalid review metadata")
	}
	if value.ReviewFormat != "v2" || value.InstanceID != plan.InstanceID || value.Action != plan.Action || value.OperationVersion == "" || value.OperationVersion != plan.OperationVersion || value.AdapterVersion == "" || value.AdapterVersion != plan.AdapterVersion || (value.Risk != "read" && value.Risk != "write") || value.TemplateID != plan.TemplateID || value.TemplateVersion != plan.TemplateVersion || value.TemplateDigest != plan.TemplateDigest || value.TemplateStepID != plan.TemplateStepID {
		return errors.New("review metadata mismatch")
	}
	return nil
}

const (
	ReviewPublic    ReviewFieldClass = "public"
	ReviewSensitive ReviewFieldClass = "sensitive"
)

func BuildCatalogReviewPreview(plan entity.OperationPlan, data []byte, catalog *actioncatalog.Catalog) (string, error) {
	if plan.GraphDigest != "" {
		return "", errors.New("graph review unavailable")
	}
	if catalog == nil {
		return "", errors.New("action catalog unavailable")
	}
	definition, ok := catalog.Lookup(plan.Action, plan.OperationVersion)
	if !ok || plan.AdapterVersion == "" {
		return "", errors.New("review version unavailable")
	}
	hasTemplate := plan.TemplateID != 0 || plan.TemplateVersion != "" || plan.TemplateDigest != "" || plan.TemplateStepID != ""
	if hasTemplate && (plan.TemplateID == 0 || plan.TemplateVersion == "" || plan.TemplateDigest == "" || plan.TemplateStepID == "") {
		return "", errors.New("incomplete template reference")
	}
	canonical, err := catalog.ValidateParameters(plan.Action, plan.OperationVersion, data)
	if err != nil {
		return "", err
	}
	classes, err := catalog.ReviewRules(plan.Action, plan.OperationVersion)
	if err != nil {
		return "", err
	}
	rules := make(map[string]ReviewFieldClass, len(classes))
	for k, v := range classes {
		rules[k] = ReviewFieldClass(v)
	}
	legacy, err := BuildReviewPreview(plan, canonical, rules)
	if err != nil {
		return "", err
	}
	var preview struct {
		Parameters map[string]any `json:"parameters"`
	}
	decoder := json.NewDecoder(bytes.NewBufferString(legacy))
	decoder.UseNumber()
	if err := decoder.Decode(&preview); err != nil {
		return "", err
	}
	result := struct {
		ReviewFormat     string         `json:"reviewFormat"`
		InstanceID       uint64         `json:"instanceId"`
		Action           string         `json:"action"`
		OperationVersion string         `json:"operationVersion"`
		AdapterVersion   string         `json:"adapterVersion"`
		Risk             string         `json:"risk"`
		TemplateID       uint64         `json:"templateId,omitempty"`
		TemplateVersion  string         `json:"templateVersion,omitempty"`
		TemplateDigest   string         `json:"templateDigest,omitempty"`
		TemplateStepID   string         `json:"templateStepId,omitempty"`
		Parameters       map[string]any `json:"parameters"`
	}{"v2", plan.InstanceID, plan.Action, plan.OperationVersion, plan.AdapterVersion, definition.Risk, plan.TemplateID, plan.TemplateVersion, plan.TemplateDigest, plan.TemplateStepID, preview.Parameters}
	encoded, err := json.Marshal(result)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

// Rules must be provided by a trusted server-side Action schema, never by a caller.
func BuildReviewPreview(plan entity.OperationPlan, data []byte, rules map[string]ReviewFieldClass) (string, error) {
	if plan.InstanceID == 0 || plan.Action == "" || rules == nil {
		return "", errors.New("review schema unavailable")
	}
	canonical, _, err := entity.CanonicalParameters(data)
	if err != nil {
		return "", err
	}
	decoder := json.NewDecoder(bytes.NewReader(canonical))
	decoder.UseNumber()
	var values map[string]any
	if err := decoder.Decode(&values); err != nil {
		return "", err
	}
	display := make(map[string]any, len(values))
	for key, value := range values {
		switch rules[key] {
		case ReviewPublic:
			switch value.(type) {
			case nil, bool, string, json.Number:
				display[key] = value
			default:
				return "", errors.New("nested public field cannot be reviewed")
			}
		case ReviewSensitive:
			display[key] = "[redacted]"
		default:
			return "", errors.New("parameter is not approved for review")
		}
	}
	encoded, err := json.Marshal(struct {
		InstanceID uint64         `json:"instanceId"`
		Action     string         `json:"action"`
		Parameters map[string]any `json:"parameters"`
	}{plan.InstanceID, plan.Action, display})
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}
