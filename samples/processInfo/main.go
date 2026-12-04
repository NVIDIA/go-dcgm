package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/NVIDIA/go-dcgm/pkg/dcgm"
	"github.com/NVIDIA/go-dcgm/samples/internal/processoutput"
)

// NOTE: The "WatchPidFields()" function must be initially called (as root) BEFORE starting the process to be monitored:
//  1. Run as root, for enabling health watches
//     sudo dcgmi stats -e
//  2. Start process to be monitored
//  3. Run processInfo. This is equivalent to "dcgmi stats --pid ENTERPID -v"
//     bazel run //samples/processInfo -- -pid PID
func main() {
	process := flag.Uint("pid", 0, "Provide pid to get this process information.")
	flag.Parse()

	if err := run(*process); err != nil {
		log.Panicln(err)
	}
}

// processInfoOps lists the operations used to query and print process information.
type processInfoOps struct {
	initSession    func() (func(), error)
	watchPidFields func() (dcgm.GroupHandle, error)
	getProcessInfo func(dcgm.GroupHandle, uint) ([]dcgm.ProcessInfo, error)
	destroyGroup   func(dcgm.GroupHandle) error
	wait           func(time.Duration)
	write          func(dcgm.ProcessInfo) error
}

// run uses the embedded DCGM session and stdout for one process-info query.
func run(pid uint) error {
	return runWithOps(pid, processInfoOps{
		initSession: func() (func(), error) {
			return dcgm.Init(dcgm.Embedded)
		},
		watchPidFields: dcgm.WatchPidFields,
		getProcessInfo: dcgm.GetProcessInfo,
		destroyGroup:   dcgm.DestroyGroup,
		wait:           time.Sleep,
		write: func(info dcgm.ProcessInfo) error {
			return processoutput.Write(os.Stdout, info)
		},
	})
}

// runWithOps acquires a DCGM session reference and creates a watched group for one query.
// It destroys the group before shutdown and combines query, output, and cleanup errors.
func runWithOps(pid uint, ops processInfoOps) (err error) {
	cleanup, err := ops.initSession()
	if err != nil {
		return fmt.Errorf("initialize DCGM: %w", err)
	}
	defer cleanup()

	group, err := ops.watchPidFields()
	if err != nil {
		return fmt.Errorf("watch process fields: %w", err)
	}
	defer func() {
		if cleanupErr := ops.destroyGroup(group); cleanupErr != nil {
			err = errors.Join(err, fmt.Errorf("destroy process-info group: %w", cleanupErr))
		}
	}()

	log.Println("Enabling DCGM watches to start collecting process stats. This may take a few seconds....")
	ops.wait(3 * time.Second)

	pidInfo, err := ops.getProcessInfo(group, pid)
	if err != nil {
		return fmt.Errorf("get process info: %w", err)
	}

	for i := range pidInfo {
		if err := ops.write(pidInfo[i]); err != nil {
			return fmt.Errorf("write process info: %w", err)
		}
	}

	return nil
}
