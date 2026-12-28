package containerruntime

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/qualification"
)

func TestQualificationBeforeWork(t *testing.T) {
	const correct = `{"schemaVersion":1,"device":"cuda","epochs":20,"weights":[1.758315],"bias":0.558448,"meanSquaredError":0.075109}`
	for _, scenario := range []string{"ok", "untrusted", "foreign", "wrong answer", "failed cleanup", "cancel", "missing start"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			s := testSpec()
			s.Image = linearRecipe + "@sha256:" + strings.Repeat("a", 64)
			if scenario == "foreign" {
				s.Image = testImage
			}
			s.InputJSON = []byte(`{"private":true}`)
			started, verified, calls := 0, 0, 0
			if scenario != "missing start" {
				s.OnStarted = func(context.Context) error { started++; return nil }
			}
			verify := func(_ context.Context, image string) error {
				verified++
				if image != s.Image {
					t.Fatal("wrong digest")
				}
				if scenario == "untrusted" {
					return errors.New("signature failure")
				}
				return nil
			}
			run := func(ctx context.Context, actual Spec) (Result, error) {
				calls++
				if actual.Image != s.Image || actual.GPUUUID != s.GPUUUID || verified != 1 || actual.LeaseID != s.LeaseID {
					t.Fatal("wrong qualification scope")
				}
				if calls == 1 {
					if string(actual.InputJSON) != qualification.Sample || actual.OnStarted != nil {
						t.Fatal("private input or authorization in probe")
					}
					switch scenario {
					case "failed cleanup":
						return Result{}, errors.New("cleanup failed")
					case "wrong answer":
						return Result{OutputJSON: []byte("{}")}, nil
					case "cancel":
						cancel()
					}
					return Result{OutputJSON: []byte(correct)}, nil
				}
				if scenario != "ok" || string(actual.InputJSON) != string(s.InputJSON) {
					t.Fatal("unqualified work")
				}
				return Result{}, actual.OnStarted(ctx)
			}
			_, err := runQualified(ctx, s, verify, run)
			if scenario == "ok" {
				if err != nil || started != 1 || calls != 2 {
					t.Fatal("did not start exactly once", err)
				}
			} else if err == nil || started != 0 || calls > 1 || ((scenario == "untrusted" || scenario == "foreign" || scenario == "missing start") && calls != 0) {
				t.Fatal("failed open")
			}
		})
	}
}
