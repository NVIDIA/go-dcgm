package main

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/NVIDIA/go-dcgm/pkg/dcgm"
)

const (
	header = `# gpu   pwr  temp    sm   mem   enc   dec  mclk  pclk
# Idx     W     C     %     %     %     %   MHz   MHz`
)

// formatValue prints N/A for DCGM blank or not-supported readings, like dcgmi dmon.
func formatValue(value int64) string {
	if dcgm.IsInt64Blank(value) {
		return "N/A"
	}
	return strconv.FormatInt(value, 10)
}

// formatPower prints whole watts, or N/A for a blank or not-supported reading.
func formatPower(watts float64) string {
	if dcgm.IsFloat64Blank(watts) {
		return "N/A"
	}
	return strconv.FormatInt(int64(watts), 10)
}

// modelled on nvidia-smi dmon
// dcgmi dmon -e 155,150,203,204,206,207,100,101
func main() {
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)

	cleanup, err := dcgm.Init(dcgm.Embedded)
	if err != nil {
		log.Panicln(err)
	}
	defer cleanup()

	gpus, err := dcgm.GetSupportedDevices()
	if err != nil {
		log.Panicln(err)
	}

	ticker := time.NewTicker(time.Second * 1)
	defer ticker.Stop()

	fmt.Println(header)

	for {
		select {
		case <-ticker.C:
			for _, gpu := range gpus {
				st, err := dcgm.GetDeviceStatus(gpu)
				if err != nil {
					log.Panicln(err)
				}

				fmt.Printf("%5d %5s %5s %5s %5s %5s %5s %5s %5s\n",
					gpu, formatPower(st.Power), formatValue(st.Temperature),
					formatValue(st.Utilization.GPU), formatValue(st.Utilization.Memory),
					formatValue(st.Utilization.Encoder), formatValue(st.Utilization.Decoder),
					formatValue(st.Clocks.Memory), formatValue(st.Clocks.Cores))
			}

		case <-sigs:
			return
		}
	}
}
