package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/configmerge"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
)

type previewResolver struct{}

func (previewResolver) ResolveConfigSnapshot(_ context.Context, id uint64) (map[string]configmerge.FieldRule, []configmerge.Layer, error) {
	if id != 2 {
		return nil, nil, errors.New("forbidden")
	}
	return map[string]configmerge.FieldRule{"x": {Mode: configmerge.Scalar, Class: configmerge.Ordinary}}, []configmerge.Layer{{Scope: configmerge.Global, Source: "server", Fields: map[string]configmerge.Change{"x": {Value: 1}}}}, nil
}
func TestConfigPreviewRequiresTrustedResolverAndActor(t *testing.T) {
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 2})
	if _, err := (ConfigPreviewService{}).Preview(ctx, 2); err == nil {
		t.Fatal("missing resolver accepted")
	}
	svc := ConfigPreviewService{Resolver: previewResolver{}}
	if _, err := svc.Preview(context.Background(), 2); err == nil {
		t.Fatal("anonymous accepted")
	}
	if _, err := svc.Preview(ctx, 3); err == nil {
		t.Fatal("unauthorized instance accepted")
	}
	v, err := svc.Preview(ctx, 2)
	if err != nil || v.Values["x"] != 1 {
		t.Fatalf("preview=%+v err=%v", v, err)
	}
}
