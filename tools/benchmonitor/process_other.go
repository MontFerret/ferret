//go:build !unix

package main

import "os/exec"

func cancelProcessTree(_ *exec.Cmd) {}
