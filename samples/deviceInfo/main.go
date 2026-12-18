package main

import (
	"flag"
	"log"
	"os"

	"github.com/NVIDIA/go-dcgm/pkg/dcgm"
	"github.com/NVIDIA/go-dcgm/samples/internal/deviceoutput"
)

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

	for i := uint(0); i < count; i++ {
		deviceInfo, err := dcgm.GetDeviceInfo(i)
		if err != nil {
			log.Panicln(err)
		}

		if err = deviceoutput.Template.Execute(os.Stdout, deviceInfo); err != nil {
			log.Panicln("Template error:", err)
		}
	}
}
