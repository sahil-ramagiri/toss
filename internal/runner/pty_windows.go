//go:build windows

package runner

import (
	"fmt"
	"os/exec"

	"github.com/sahil-ramagiri/toss/internal/proto"
)

func startPTY(cmd *exec.Cmd, hello proto.Hello, opts Options) (*Session, error) {
	return nil, fmt.Errorf("PTY mode is not yet supported on Windows; rerun with --mode=pipe")
}
