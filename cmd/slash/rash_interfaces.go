package main

import "context"

// Modeller asks a local model for a slayer set. It is an interface so
// tests run without a server.
type Modeller interface {
	// Complete sends the instruction and the request, and gives the text
	// of the model's answer, which is one JSON object.
	Complete(ctx context.Context, instruction, request string) (string, error)
}

// Readier finds out whether a model server answers, and runs the hook
// crush declares to bring one up. It is an interface so tests start no
// process and open no connection.
type Readier interface {
	// Answers is whether the server at base answers at all.
	Answers(ctx context.Context, base string) bool
	// RunHook runs one PreModelUse hook command for the provider and
	// model, as crush does: the JSON payload on its standard input, the
	// CRUSH_* variables in its environment, and at most timeoutSeconds. A
	// non-nil error is the reason it failed.
	RunHook(ctx context.Context, command string, timeoutSeconds int,
		provider, model string) error
}

// Drawer draws a set file as a small preview picture. It is an interface
// so tests run without a graphics card.
type Drawer interface {
	// Draw draws the set at setPath into a picture at picturePath.
	Draw(ctx context.Context, setPath, picturePath string) error
}
