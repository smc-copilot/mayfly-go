package init

import (
	"encoding/base64"
	"encoding/json"
	"testing"
)

func TestParameterKeyConfigurationIsExplicitAndDoesNotEnableWrites(t *testing.T) {
	t.Setenv("MAYFLY_APPOPS_PARAMETER_KEYS", "")
	if _, err := loadParameterCodec(); err == nil {
		t.Fatal("missing keys accepted")
	}
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	data, err := json.Marshal(parameterKeyConfig{CurrentVersion: "v1", Keys: map[string]string{"v1": key}})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("MAYFLY_APPOPS_PARAMETER_KEYS", string(data))
	if codec, err := loadParameterCodec(); err != nil || codec == nil {
		t.Fatal("valid keys rejected")
	}
	t.Setenv("MAYFLY_APPOPS_PARAMETER_KEYS", `{"currentVersion":"v2","keys":{"v1":"invalid"}}`)
	if _, err := loadParameterCodec(); err == nil {
		t.Fatal("invalid key accepted")
	}
}
