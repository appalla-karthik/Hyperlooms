package windowsdirectml

import (
	"strings"
	"testing"
)

func TestParseAdaptersKeepsOnlyHealthyAMDAndDoesNotTreatMemoryAsQualification(t *testing.T) {
	input := `[{"Name":"AMD Radeon(TM) RX 6500M","PNPDeviceID":"PCI\\VEN_1002&DEV_743F","DriverVersion":"32.0.11020.16","AdapterRAM":4294967295,"Status":"OK"},{"Name":"AMD Radeon(TM) Graphics","PNPDeviceID":"PCI\\VEN_1002&DEV_1638","DriverVersion":"31.0.21914.8004","AdapterRAM":1073741824,"Status":"OK"},{"Name":"Microsoft Basic Display Adapter","PNPDeviceID":"PCI\\VEN_1414","Status":"OK"}]`
	adapters, err := parseAdapters([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	if len(adapters) != 2 || !adapters[0].DiscreteCandidate || adapters[1].DiscreteCandidate ||
		adapters[0].ReportedAdapterRAMBytes != 4294967295 || len(adapters[0].HardwareIDHash) != 16 ||
		!strings.HasPrefix(adapters[0].GPUUUID, "GPU-") || len(adapters[0].GPUUUID) != 40 {
		t.Fatalf("unexpected diagnostic inventory: %+v", adapters)
	}
	if strings.Contains(adapters[0].HardwareIDHash, "VEN_") {
		t.Fatal("raw hardware ID leaked")
	}
}

func TestParseAdaptersAcceptsSingleObjectAndRejectsMalformedOutput(t *testing.T) {
	single := `{"Name":"AMD Radeon(TM) RX 6500M","PNPDeviceID":"PCI\\VEN_1002&DEV_743F","Status":"OK"}`
	adapters, err := parseAdapters([]byte(single))
	if err != nil || len(adapters) != 1 {
		t.Fatalf("single CIM object: %+v, %v", adapters, err)
	}
	for _, raw := range []string{"", "null", "{} {}", strings.Repeat("a", 65537)} {
		if _, err := parseAdapters([]byte(raw)); err == nil {
			t.Fatalf("accepted malformed discovery output %q", raw[:min(len(raw), 16)])
		}
	}
}
