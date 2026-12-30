package main

import (
	"os/exec"
	"syscall"
)

func protectChild(p *exec.Cmd) { p.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL} }
