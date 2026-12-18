// Package deviceoutput formats a dcgm.Device as the text report that the
// deviceInfo and restApi samples print.
package deviceoutput

import (
	"fmt"
	"text/template"

	"github.com/NVIDIA/go-dcgm/pkg/dcgm"
)

// Template prints one dcgm.Device. Each value comes from its Reading, so a
// value DCGM could not report prints as "N/A" rather than as a marker.
var Template = template.Must(template.New("deviceInfo").Funcs(template.FuncMap{
	"text":    readingText[string],
	"number":  readingText[uint],
	"integer": readingText[int64],
}).Parse(`Driver Version         : {{text .Identifiers.DriverVersionReading}}
GPU                    : {{.GPU}}
DCGMSupported          : {{.DCGMSupported}}
UUID                   : {{text .UUIDReading}}
Brand                  : {{text .Identifiers.BrandReading}}
Model                  : {{text .Identifiers.ModelReading}}
Serial Number          : {{text .Identifiers.SerialReading}}
Vbios                  : {{text .Identifiers.VbiosReading}}
InforomImage Version   : {{text .Identifiers.InforomImageVersionReading}}
Bus ID                 : {{text .PCI.BusIDReading}}
BAR1 (MB)              : {{number .PCI.BAR1Reading}}
FrameBuffer Memory (MB): {{number .PCI.FBTotalReading}}
PCIe Max Generation    : {{integer .PCI.MaxLinkGeneration}}
PCIe Max Width         : {{integer .PCI.MaxLinkWidth}}
Power (W)              : {{number .PowerReading}}
CPUAffinity            : {{text .CPUAffinityReading}}
P2P Available          : {{if not .Topology}}None{{else}}{{range .Topology}}
    GPU{{.GPU}} - (BusID){{text .BusIDReading}} - {{.Link.PCIPaths}}{{end}}{{end}}
---------------------------------------------------------------------
`))

// readingText returns a reading's value as text, or "N/A" when DCGM did not
// report a value.
func readingText[T any](reading dcgm.Reading[T]) string {
	if !reading.OK() {
		return "N/A"
	}
	return fmt.Sprint(reading.Value)
}
