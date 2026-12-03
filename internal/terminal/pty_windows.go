//go:build windows

package terminal

import (
	"context"
	"io"
	"os"
	"os/exec"
)

type execSession struct {
	rw     io.ReadWriteCloser
	resize func(cols, rows uint16)
	wait   func() error
}

type pipeRWC struct {
	io.Reader
	io.WriteCloser
}

func startInteractiveExec(ctx context.Context, dockerBin, containerID, ps1 string) (*execSession, error) {
	cmd := exec.CommandContext(
		ctx,
		dockerBin,
		"exec",
		"-i",
		"-e", "TERM=xterm-256color",
		"-e", "PS1="+ps1,
		containerID,
		"sh", "-i",
	)
	cmd.Env = os.Environ()
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &execSession{
		rw:     pipeRWC{Reader: stdout, WriteCloser: stdin},
		resize: func(_, _ uint16) {},
		wait:   cmd.Wait,
	}, nil
}
