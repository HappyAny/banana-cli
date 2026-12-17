// SPDX-License-Identifier: GPL-3.0-only
// Package engine executes one user-directed image task. Each implementation
// owns its own authentication and there is no implicit fallback.
package engine

import (
	"banana-cli/internal/picture"
	"context"
)

type Request struct {
	Prompt                 string
	Model, Pixels, Quality string
	Edit                   bool
	Inputs                 []picture.Input
	Ratio, Size            string
	Transparent            bool
}
type Generator interface {
	Generate(context.Context, Request) ([]byte, error)
}
