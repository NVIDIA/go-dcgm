package main

import (
	"flag"
	"log"
	"os"
	"strconv"
	"text/template"

	"github.com/NVIDIA/go-dcgm/pkg/dcgm"
)

const (
	deviceInfo = `Driver Version         : {{.Identifiers.DriverVersion}}
GPU		       : {{.GPU}}
DCGMSupported          : {{.DCGMSupported}}
UUID                   : {{.UUID}}
Brand                  : {{.Identifiers.Brand}}
Model                  : {{.Identifiers.Model}}
Serial Number          : {{.Identifiers.Serial}}
Vbios                  : {{or .Identifiers.Vbios "N/A"}}
InforomImage Version   : {{.Identifiers.InforomImageVersion}}
Bus ID                 : {{.PCI.BusID}}
BAR1 (MB)              : {{uint32Field .PCI.BAR1}}
FrameBuffer Memory (MB): {{uint32Field .PCI.FBTotal}}
Bandwidth (MB/s)       : {{or .PCI.Bandwidth "N/A"}}
Power (W)              : {{uint32Field .Power}}
CPUAffinity            : {{or .CPUAffinity "N/A"}}
P2P Available          : {{if not .Topology}}None{{else}}{{range .Topology}}
    GPU{{.GPU}} - (BusID){{.BusID}} - {{.Link.PCIPaths}}{{end}}{{end}}
---------------------------------------------------------------------
`
)

// formatUint32Field formats a native 32-bit device attribute such as power or
// memory size. Zero and DCGM blank or not-supported values print as N/A.
func formatUint32Field(value uint) string {
	if value == 0 || uint64(value) >= uint64(dcgm.DCGM_FT_INT32_BLANK) {
		return "N/A"
	}
	return strconv.FormatUint(uint64(value), 10)
}

var (
	connectAddr = flag.String("connect", "localhost", "Provide nv-hostengine connection address.")
	isSocket    = flag.String("socket", "0", "Connecting to Unix socket?")
)

// mini version of nvidia-smi -q
// dcgmi discovery -i apc
func main() {
	// choose dcgm hostengine running mode
	// 1. dcgm.Embedded
	// 2. dcgm.Standalone -connect "addr", -socket "isSocket"
	// 3. dcgm.StartHostengine
	flag.Parse()

	cleanup, err := dcgm.Init(dcgm.Standalone, *connectAddr, *isSocket)
	if err != nil {
		log.Panicln(err)
	}

	defer cleanup()

	count, err := dcgm.GetAllDeviceCount()
	if err != nil {
		log.Panicln(err)
	}

	t := template.Must(template.New("Device").Funcs(template.FuncMap{"uint32Field": formatUint32Field}).Parse(deviceInfo))

	for i := uint(0); i < count; i++ {
		deviceInfo, err := dcgm.GetDeviceInfo(i)
		if err != nil {
			log.Panicln(err)
		}

		if err = t.Execute(os.Stdout, deviceInfo); err != nil {
			log.Panicln("Template error:", err)
		}
	}
}
