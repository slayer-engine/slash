package main

import (
	"context"
	"fmt"
	"path/filepath"
)

// These records are local, and describe the turns behind a single still.
type sceneAuthorTurn struct {
	System     string `json:"system"`
	User       string `json:"user"`
	Reply      string `json:"reply"`
	RawPrefix  string `json:"raw_prefix,omitempty"`
	Contract   string `json:"output_contract,omitempty"`
	AnchorSHA  string `json:"studio_anchor_sha256,omitempty"`
	TokenLimit int    `json:"max_tokens,omitempty"`
}

// AuthorTranscriber is a model that knows what it really sent: the native
// author's instruction, token limit and studio anchor go in its transcript
// in place of the generic request.
type AuthorTranscriber interface {
	Modeller
	// Transcribe gives the turn as the model itself saw it.
	Transcribe(turn sceneAuthorTurn, user string) sceneAuthorTurn
}

// Transcribe is the native author's turn: its own instruction, the raw
// prompt it ran and, for a studio, the pinned anchor it was held to.
func (native mlxSceneAuthor) Transcribe(turn sceneAuthorTurn, user string) sceneAuthorTurn {
	turn.System = native.instruction
	turn.TokenLimit = native.tokenLimit()
	turn.RawPrefix = mlxScenePrompt(native.instruction, user)
	if native.studio != nil {
		turn.Contract, turn.AnchorSHA = studioSubjectsContract, native.studio.digest
	}
	return turn
}

// authorCompletion captures the author request and model answer for the operation’s transcript.
func (chat rashSession) authorCompletion(ctx context.Context, model Modeller, system, user string) (string, error) {
	reply, err := model.Complete(ctx, system, user)
	if chat.trace != nil && err == nil {
		turn := sceneAuthorTurn{System: system, User: user, Reply: reply}
		if native, ok := model.(AuthorTranscriber); ok {
			turn = native.Transcribe(turn, user)
		}
		*chat.trace = append(*chat.trace, turn)
	}
	return reply, err
}

// saveRejectedTurns keeps the attempted turns and final refusal for later inspection.
func (chat rashSession) saveRejectedTurns(brief string, problem error) error {
	if chat.trace == nil || len(*chat.trace) == 0 || problem == nil {
		return nil
	}
	root := filepath.Join(chat.renders, "native-attempts")
	if err := receiptDisk.MkdirAll(root, folderMode); err != nil {
		return err
	}
	dir, err := receiptDisk.MkdirTemp(root, "scene-author-")
	if err != nil {
		return err
	}
	raw, err := receiptDisk.MarshalIndent(map[string]any{"brief": brief, "model": chat.target.model, "turns": *chat.trace, "error": problem.Error()}, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, wholeSceneReceipt)
	if err := receiptDisk.WriteFile(path, raw, 0600); err != nil {
		return err
	}
	fmt.Fprintln(chat.out, "Local author diagnostic", path)
	return nil
}
