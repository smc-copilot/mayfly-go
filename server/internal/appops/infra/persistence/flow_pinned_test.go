package persistence

import (
	"context"
	"mayfly-go/internal/appops/application"
	flowdto "mayfly-go/internal/flow/application/dto"
	"testing"
)

func TestPinnedStartMissingDependenciesFailsClosed(t *testing.T) {
	s := &PinnedFlowStarter{}
	if _, err := s.StartPinned(context.Background(), "j", application.PinnedApprovalDefinition{ID: 1, Digest: "d"}, &flowdto.StarProc{BizType: "appops-operation", BizKey: "p"}); err == nil {
		t.Fatal("unconfigured starter accepted")
	}
}

func TestPinnedFlowShapeAllowsOnlyDirectHumanApproval(t *testing.T) {
	valid := `{"nodes":[{"key":"start","type":"start"},{"key":"approve","type":"usertask"},{"key":"end","type":"end"}],"edges":[{"sourceNodeKey":"start","targetNodeKey":"approve"},{"sourceNodeKey":"approve","targetNodeKey":"end"}]}`
	if err := validatePinnedFlowShape(valid); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{
		`{"nodes":[{"key":"start","type":"start"},{"key":"ai","type":"aitask"},{"key":"end","type":"end"}],"edges":[]}`,
		`{"nodes":[{"key":"start","type":"start"},{"key":"approve","type":"usertask"},{"key":"end","type":"end"}],"edges":[{"sourceNodeKey":"start","targetNodeKey":"end"},{"sourceNodeKey":"approve","targetNodeKey":"end"}]}`,
	} {
		if err := validatePinnedFlowShape(invalid); err == nil {
			t.Fatal("unsafe flow accepted")
		}
	}
}
