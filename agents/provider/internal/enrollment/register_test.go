package enrollment

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/windowsdirectml"
)

func TestDeviceRegistrationSignsFreshHardwareForTheBrowserAccount(t *testing.T) {
	model := windowsdirectml.Intel620Model
	report := windowsdirectml.SetupReport{LocalGpuSmokePass: true, VerifiedValues: 256, SharedMemory: true,
		AdapterName: model, GPUUUID: "GPU-487885f5-822e-4503-9863-a14c9109a418", DriverVersion: "31.0.1",
		TorchVersion: "2.4", DirectMLVersion: "0.2", RecipeDigest: windowsdirectml.TrialDigest(model)}
	if _, err := BeginRegistration("", report, time.Now(), 1); err == nil {
		t.Fatal("Intel must use shared memory")
	}
	r, err := BeginRegistration("", report, time.Now(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.Finish(context.Background()); err == nil {
		t.Fatal("missing local account confirmation")
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		h := req.Header
		challenge := digest([]byte(h.Get("X-HL-Key") + "/" + h.Get("X-HL-Nonce")))
		raw := h.Get("X-HL-Report")
		signature, _ := base64.RawURLEncoding.DecodeString(h.Get("X-HL-Proof"))
		body, _ := base64.RawURLEncoding.DecodeString(raw)
		var evidence hardwareReport
		if challenge != r.Challenge || req.URL.Path != "/api/v1/presence/register" ||
			!ed25519.Verify(r.key.Public().(ed25519.PublicKey), []byte("HL3/register/"+challenge+"/check/"+raw), signature) ||
			json.Unmarshal(body, &evidence) != nil || evidence.Values != 256 || evidence.GPU != report.GPUUUID ||
			evidence.Runtime != "2.4/0.2" || evidence.Driver != "31.0.1" || !evidence.Passed {
			t.Error("invalid registration envelope")
		}
		json.NewEncoder(w).Encode(confirmation{Account: "test", Owner: "abc"})
	}))
	defer server.Close()
	got, err := r.exchange(context.Background(), server.Client(), server.URL, "check")
	if err != nil || got.Account != "test" {
		t.Fatalf("lookup: %v, %v", got, err)
	}
}
