//go:build !linux

package main

import "os/exec"

func protectChild(p *exec.Cmd) {}
