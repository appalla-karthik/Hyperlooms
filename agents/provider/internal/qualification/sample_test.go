package qualification

import (
	"fmt"
	"strings"
	"testing"
)

func TestCalibrationPart(t *testing.T) {
	for slope, targets := range []string{"1,2,3,4", "2,4,6,8", "3,6,9,12", "4,8,12,16"} {
		data := []byte(strings.Replace(Sample, "2,4,6,8", targets, 1))
		n := Part(data)
		if n != slope+1 || Part(append(data, ' ')) != 0 {
			t.Fatal("fixture was not exact")
		}
		k := float64(n) / 2
		result := []byte(fmt.Sprintf(`{"schemaVersion":1,"device":"directml","epochs":20,"weights":[%f],"bias":%f,"meanSquaredError":%f}`, 1.758315*k, 0.558448*k, 0.075109*k*k))
		if CheckPart(result, "directml", n) != nil || CheckPart(result, "directml", n%4+1) == nil {
			t.Fatal("incorrect result binding")
		}
	}
	if Part([]byte(strings.Replace(Sample, "2,4,6,8", "5,10,15,20", 1))) != 0 {
		t.Fatal("unknown slope accepted")
	}
}

func TestReference(t *testing.T) {
	const valid = `{"schemaVersion":1,"device":"cuda","epochs":20,"weights":[1.758315],"bias":0.558448,"meanSquaredError":0.075109}`
	for _, device := range []string{"cuda", "directml"} {
		if err := Check([]byte(strings.ReplaceAll(valid, "cuda", device)), device); err != nil {
			t.Fatal(err)
		}
	}
	for _, bad := range []string{
		valid + valid, strings.ReplaceAll(valid, "cuda", "cpu"), strings.ReplaceAll(valid, "20", "19"),
		strings.ReplaceAll(valid, "1.758315", "1.71"), strings.ReplaceAll(valid, "0.558448", "null"),
		strings.ReplaceAll(valid, "0.075109", "0.075109, \"epochs\":20"),
		strings.ReplaceAll(valid, "0.075109", "0.075109, \"unrelated\":0"),
	} {
		if Check([]byte(bad), "cuda") == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}
