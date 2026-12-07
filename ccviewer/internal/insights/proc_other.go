//go:build !unix

package insights

import "os/exec"

// There are no process groups here: cancelling kills the process alone. To be
// revisited for the Windows port, where what it started has to be ended too.
func ownGroup(*exec.Cmd) {}

func killGroup(cmd *exec.Cmd) error { return cmd.Process.Kill() }
