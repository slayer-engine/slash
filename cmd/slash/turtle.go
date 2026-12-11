package main

import (
	"context"

	"charm.land/turtle/shcoreutils"
	"mvdan.cc/sh/v3/expand"
	"mvdan.cc/sh/v3/interp"
)

// turtleCommands gives Turtle the effective shell environment. The
// middleware reads Each directly and expects a name to appear once.
func turtleCommands(next handlerFunc) handlerFunc {
	run := shcoreutils.New()(next)
	return func(ctx context.Context, args []string) error {
		here := interp.HandlerCtx(ctx)
		here.Env = effectiveEnvironment{here.Env}
		return run(interp.WithHandlerContext(ctx, here), args)
	}
}

type effectiveEnvironment struct{ expand.Environ }

// Each resolves the interpreter's outer-to-inner environment overlay.
// An unset local leaves an outer value visible to child processes.
func (env effectiveEnvironment) Each(visit func(string, expand.Variable) bool) {
	values := make(map[string]expand.Variable)
	for name, value := range env.Environ.Each {
		if value.IsSet() || !value.Local {
			values[name] = value
		}
	}
	for name, value := range values {
		if !visit(name, value) {
			return
		}
	}
}
