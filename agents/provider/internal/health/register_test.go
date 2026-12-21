package health

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/windowsdirectml"
)

func TestRegisterRequiresFreshCheckAndSameOrigin(t *testing.T) {
	s := NewServer("127.0.0.1:9091", nil)
	s.runtimeSupported = true
	s.onActivated = func() {}
	request := func(origin string) int {
		r := httptest.NewRequest("POST", "http://127.0.0.1:9091/api/setup/register", strings.NewReader(`{"action":"start","gpu":"GPU-test"}`))
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Hyperlooms-Action", "register-pc")
		w := httptest.NewRecorder()
		s.registerDevice(w, r)
		return w.Code
	}
	if request("https://example.org") != 403 {
		t.Fatal("cross-site registration allowed")
	}
	const origin = "http://127.0.0.1:9091"
	for _, pass := range []bool{false, true} {
		s.setupResult = &windowsdirectml.SetupReport{LocalGpuSmokePass: pass, GPUUUID: "GPU-test"}
		s.checkedAt = time.Now().Add(-16 * time.Minute)
		if !pass {
			s.checkedAt = time.Now()
		}
		if request(origin) != 409 || s.registration != nil {
			t.Fatal("missing GPU evidence allowed")
		}
	}
}
