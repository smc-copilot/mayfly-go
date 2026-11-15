package application

import (
	"context"
	"mayfly-go/internal/flow/application/dto"
	"testing"
)

func TestGenericStartRejectsAppopsReservedType(t *testing.T) {
	p := &procinstAppImpl{}
	if _, err := p.StartProc(context.Background(), 1, &dto.StarProc{BizType: "appops-operation", BizKey: "plan"}); err == nil {
		t.Fatal("reserved business accepted by generic starter")
	}
}
