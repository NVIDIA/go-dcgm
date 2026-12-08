package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"text/template"

	"github.com/NVIDIA/go-dcgm/pkg/dcgm"
)

func TestPrinterDiscardsPartialRenderOnError(t *testing.T) {
	tmpl := template.Must(template.New("failure").Parse("prefix {{.Known}} suffix {{.Missing}}"))
	req := httptest.NewRequest(http.MethodGet, "/status", http.NoBody)
	resp := httptest.NewRecorder()

	printer(resp, req, struct{ Known string }{Known: "rendered"}, tmpl)

	if resp.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", resp.Code)
	}
	body := resp.Body.String()
	if got, want := body, internalServerErrorMessage+"\n"; got != want {
		t.Fatalf("body = %q, want %q", got, want)
	}
	if strings.Contains(body, "can't evaluate field Missing") || strings.Contains(body, "prefix") || strings.Contains(body, "rendered") {
		t.Fatalf("response exposes rendering details: %q", body)
	}
}

func TestProcessPrintRendersAllEntries(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/process/42", http.NoBody)
	resp := httptest.NewRecorder()

	processPrint(resp, req, []dcgm.ProcessInfo{{PID: 42, GPU: 0}, {PID: 42, GPU: 1}})

	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.Code)
	}
	body := resp.Body.String()
	if strings.Count(body, "PID                          : 42") != 2 {
		t.Fatalf("body does not contain both process entries: %q", body)
	}
	if first, second := strings.Index(body, "GPU ID                       : 0"), strings.Index(body, "GPU ID                       : 1"); first < 0 || second <= first {
		t.Fatalf("process entries are missing or out of order: %q", body)
	}
}

func TestDeviceTemplatesPrintNotAvailableForBlankValues(t *testing.T) {
	// The native 32-bit attribute value DCGM_INT32_NOT_SUPPORTED, as GetDeviceInfo returns it.
	notSupported32 := uint(dcgm.DCGM_FT_INT32_NOT_SUPPORTED)
	device := dcgm.Device{
		GPU:   0,
		Power: notSupported32,
		PCI:   dcgm.PCIInfo{BAR1: notSupported32, FBTotal: 0, Bandwidth: 4000},
	}
	status := dcgm.DeviceStatus{
		Power:       dcgm.DCGM_FT_FP64_NOT_SUPPORTED,
		Temperature: 47,
		Clocks:      dcgm.ClockInfo{Cores: 2411, Memory: dcgm.DCGM_FT_INT64_NOT_SUPPORTED},
	}

	var info, stat strings.Builder
	if err := deviceInfoTemplate.Execute(&info, device); err != nil {
		t.Fatalf("render device info: %v", err)
	}
	if err := deviceStatusTemplate.Execute(&stat, status); err != nil {
		t.Fatalf("render device status: %v", err)
	}

	for _, want := range []string{
		"BAR1 (MB)              : N/A\n",
		"FrameBuffer Memory (MB): N/A\n",
		"Bandwidth (MB/s)       : 4000\n",
		"Power (W)              : N/A\n",
	} {
		if !strings.Contains(info.String(), want) {
			t.Errorf("device info missing %q:\n%s", want, info.String())
		}
	}
	for _, want := range []string{
		"Power (W)\t\t: N/A\n",
		"Temperature (°C)        : 47\n",
		"Memory Clock (MHz)      : N/A\n",
		"SM Clock (MHz)          : 2411\n",
	} {
		if !strings.Contains(stat.String(), want) {
			t.Errorf("device status missing %q:\n%s", want, stat.String())
		}
	}
}

func TestFieldFormatters(t *testing.T) {
	tests := []struct {
		name string
		got  string
		want string
	}{
		{"uint32 value", formatUint32Field(250), "250"},
		{"uint32 zero", formatUint32Field(0), "N/A"},
		{"uint32 blank", formatUint32Field(uint(dcgm.DCGM_FT_INT32_BLANK)), "N/A"},
		{"uint32 not supported", formatUint32Field(uint(dcgm.DCGM_FT_INT32_NOT_SUPPORTED)), "N/A"},
		{"uint32 below blank", formatUint32Field(uint(dcgm.DCGM_FT_INT32_BLANK - 1)), "2147483631"},
		{"int64 zero", formatInt64Field(0), "0"},
		{"int64 value", formatInt64Field(2411), "2411"},
		{"int64 not supported", formatInt64Field(dcgm.DCGM_FT_INT64_NOT_SUPPORTED), "N/A"},
		{"float64 value", formatFloat64Field(11.271), "11.271"},
		{"float64 not supported", formatFloat64Field(dcgm.DCGM_FT_FP64_NOT_SUPPORTED), "N/A"},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, tt.got, tt.want)
		}
	}
}
