package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"text/template"
	"time"

	"github.com/NVIDIA/go-dcgm/pkg/dcgm"
)

const diagOutput = `DCGM {{.DCGMVersion}}	Driver {{.DriverVersion}}
{{range .Entities -}}
Entity {{entity .Entity}}	Serial {{.SerialNumber}}	SKU {{.SKUDeviceID}}
{{end -}}
{{range .SystemErrors -}}
System error	code={{.Code}}	category={{.Category}}	severity={{.Severity}}	{{.Message}}
{{end -}}
{{range .Tests -}}
[{{.Category}}] {{.Name}}	{{.Status}}	Plugin {{.PluginName}}
{{range .Results}}  Result {{entity .Entity}}	{{.Status}}
{{end -}}
{{range .Errors}}  Error {{entity .Entity}}	code={{.Code}}	category={{.Category}}	severity={{.Severity}}	{{.Message}}
{{end -}}
{{range .Info}}  Info {{entity .Entity}}	{{.Message}}
{{end -}}
{{if .AuxData}}  Auxiliary data	version={{.AuxDataVersion}}	{{.AuxData}}
{{end -}}
{{end -}}
`

func entityLabel(entity dcgm.GroupEntityPair) string {
	if entity.EntityGroupId == dcgm.FE_NONE {
		return "global"
	}
	return fmt.Sprintf("%s %d", entity.EntityGroupId, entity.EntityId)
}

func newDiagOutputTemplate() *template.Template {
	return template.Must(template.New("Diag").Funcs(template.FuncMap{"entity": entityLabel}).Parse(diagOutput))
}

type diagOptions struct {
	testName, parameter string
	timeout             time.Duration
}

func (opts diagOptions) validate() error {
	if opts.testName == "" && (opts.parameter != "" || opts.timeout != 0) {
		return errors.New("-parameter and -timeout require -test")
	}
	return nil
}

func main() {
	var opts diagOptions
	flag.StringVar(&opts.testName, "test", "", "named diagnostic test (default: quick diagnostic level)")
	flag.StringVar(&opts.parameter, "parameter", "", "testName.parameterName=value")
	flag.DurationVar(&opts.timeout, "timeout", 0, "diagnostic timeout with a unit, e.g. 90s; must be whole seconds (named test only)")
	flag.Parse()
	if err := opts.validate(); err != nil {
		log.Fatal(err)
	}
	if err := run(os.Stdout, opts, func() (func(), error) { return dcgm.Init(dcgm.Embedded) },
		dcgm.RunDiag, dcgm.ActionValidate); err != nil {
		log.Panicln(err)
	}
}

func run(out io.Writer, opts diagOptions, openSession func() (func(), error),
	quick func(dcgm.DiagType, dcgm.GroupHandle) (dcgm.DiagResults, error),
	named func(dcgm.DiagnosticRequest) (dcgm.DiagResults, error),
) error {
	cleanup, err := openSession()
	if err != nil {
		return fmt.Errorf("initialize DCGM: %w", err)
	}
	defer cleanup()

	var results dcgm.DiagResults
	operation := "run quick diagnostic"
	if opts.testName == "" {
		results, err = quick(dcgm.DiagQuick, dcgm.GroupAllGPUs())
	} else {
		operation = "run named diagnostic"
		request := dcgm.DiagnosticRequest{TestNames: []string{opts.testName}, Timeout: opts.timeout}
		if opts.parameter != "" {
			request.TestParameters = []string{opts.parameter}
		}
		results, err = named(request)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", operation, err)
	}
	if err := newDiagOutputTemplate().Execute(out, results); err != nil {
		return fmt.Errorf("write diagnostic results: %w", err)
	}
	return nil
}
