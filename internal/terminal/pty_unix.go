//go:build !windows

package terminal

import (
	"context"
	"io"
	"os"
	"os/exec"

	"github.com/creack/pty"
)

type execSession struct {
	rw     io.ReadWriteCloser
	resize func(cols, rows uint16)
	wait   func() error
}

func startInteractiveExec(ctx context.Context, dockerBin, containerID, ps1 string) (*execSession, error) {
	cmd := exec.CommandContext(
		ctx,
		dockerBin,
		"exec",
		"-it",
		"-e", "TERM=xterm-256color",
		"-e", "PS1="+ps1,
		containerID,
		"sh", "-i",
	)
	cmd.Env = append(os.Environ(), "PATH="+os.Getenv("PATH")+":/opt/homebrew/bin:/usr/local/bin")

	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: 100, Rows: 30})
	if err != nil {
		return nil, err
	}

	return &execSession{
		rw: ptmx,
		resize: func(cols, rows uint16) {
			_ = pty.Setsize(ptmx, &pty.Winsize{Cols: cols, Rows: rows})
		},
		wait: cmd.Wait,
	}, nil
}
