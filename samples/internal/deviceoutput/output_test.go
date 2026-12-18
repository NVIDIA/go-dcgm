package deviceoutput

import (
	"bytes"
	"strings"
	"testing"

	"github.com/NVIDIA/go-dcgm/pkg/dcgm"
)

// TestTemplatePrintsReadings checks that real values print as themselves and
// that a value DCGM could not report prints as "N/A", never as marker text.
func TestTemplatePrintsReadings(t *testing.T) {
	device := dcgm.Device{
		GPU:                0,
		DCGMSupported:      "Yes",
		UUIDReading:        dcgm.Reading[string]{Value: "GPU-0", State: dcgm.ValueOK},
		PowerReading:       dcgm.Reading[uint]{Value: 300, State: dcgm.ValueOK},
		CPUAffinityReading: dcgm.Reading[string]{State: dcgm.ValueNotSupported},
		PCI: dcgm.PCIInfo{
			MaxLinkGeneration: dcgm.Reading[int64]{Value: 5, State: dcgm.ValueOK},
			MaxLinkWidth:      dcgm.Reading[int64]{State: dcgm.ValueNotSupported},
		},
		Identifiers: dcgm.DeviceIdentifiers{
			// The raw marker shows that the template prints the Reading instead.
			Serial:        dcgm.DCGM_FT_STR_NOT_SUPPORTED, //nolint:staticcheck // Sets the deprecated field on purpose.
			SerialReading: dcgm.Reading[string]{State: dcgm.ValueNotSupported},
		},
	}

	var out bytes.Buffer
	if err := Template.Execute(&out, device); err != nil {
		t.Fatalf("execute template: %v", err)
	}

	text := out.String()
	for _, want := range []string{
		"UUID                   : GPU-0\n",
		"Power (W)              : 300\n",
		"PCIe Max Generation    : 5\n",
		"PCIe Max Width         : N/A\n",
		"Serial Number          : N/A\n",
		"CPUAffinity            : N/A\n",
		"P2P Available          : None\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("output lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "<<<") {
		t.Errorf("output contains DCGM marker text:\n%s", text)
	}
}
