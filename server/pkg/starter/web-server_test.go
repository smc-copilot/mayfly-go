package starter

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
)

func TestStaticCachePolicy(t *testing.T) {
	files := fstest.MapFS{
		"index.html":                {Data: []byte(`<app-config /><main>app</main>`)},
		"config.js":                 {Data: []byte(`window.globalConfig = {}`)},
		"assets/js/abc123-index.js": {Data: []byte(`console.log("app")`)},
	}
	for _, contextPath := range []string{"", "/mayfly"} {
		router := gin.New()
		setStatic(router, ServerConf{ContextPath: contextPath}, &StaticRouter{
			Fs: files, Paths: []string{"/", "/config.js", "/assets/*file"},
		})
		for _, tc := range []struct{ path, cache string }{
			{"/", "no-cache"},
			{"/login", "no-cache"},
			{"/config.js", "no-cache"},
			{"/assets/js/abc123-index.js", "public, max-age=31536000"},
		} {
			t.Run(contextPath+tc.path, func(t *testing.T) {
				recorder := httptest.NewRecorder()
				router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, contextPath+tc.path, nil))
				if recorder.Code != http.StatusOK {
					t.Fatalf("status = %d, want 200", recorder.Code)
				}
				if got := recorder.Header().Get("Cache-Control"); got != tc.cache {
					t.Errorf("Cache-Control = %q, want %q", got, tc.cache)
				}
				if tc.path == "/" || tc.path == "/login" {
					if !strings.Contains(recorder.Body.String(), `window.__APP_CONFIG__`) {
						t.Error("HTML entry is missing injected application configuration")
					}
				}
			})
		}
	}
}
