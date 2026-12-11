package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const wholeSceneReceipt = "scene-author.json"

// saveArtistScene writes the generated scene with its brief, omissions and model prompt.
func (chat rashSession) saveArtistScene(brief, scene string, omissions []string) (string, error) {
	path, err := chat.save(scene)
	if err != nil {
		return "", err
	}
	entry := struct {
		Brief     string             `json:"brief"`
		Model     string             `json:"model"`
		Hash      string             `json:"scene_sha256"`
		Omissions []string           `json:"reported_omissions,omitempty"`
		Turns     *[]sceneAuthorTurn `json:"local_turns,omitempty"`
	}{brief, chat.target.model, fmt.Sprintf("%x", sha256.Sum256([]byte(scene))), omissions, chat.trace}
	data, err := json.MarshalIndent(entry, "", "  ")
	if err == nil {
		err = os.WriteFile(filepath.Join(filepath.Dir(path), wholeSceneReceipt), data, fileMode)
	}
	return path, err
}

// showArtistPrompt opens the recorded artist prompt for the current scene.
func (loop *rashLoop) showArtistPrompt() {
	source := loop.session.Document().Name()
	brief, record, err := nativeArtistPrompt(source)
	switch {
	case errors.Is(err, os.ErrNotExist):
		loop.rashMessage(roleCount, "This set has no recorded sketch prompt. Type log for this session’s edits.")
	case err != nil:
		loop.rashMessage(roleError, safeRashText(err.Error(), false))
	default:
		loop.rashMessage(rolePlace, "Original artist prompt")
		fmt.Fprintln(loop.out, safeRashText(brief, true))
		loop.rashWorkingSet("Model receipt", record)
	}
}

// nativeArtistPrompt reads the prompt evidence adjacent to an authored scene.
func nativeArtistPrompt(source string) (string, string, error) {
	path := filepath.Join(filepath.Dir(source), nativeReceiptFile)
	record, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		path = filepath.Join(filepath.Dir(source), wholeSceneReceipt)
		record, err = os.Open(path)
	}
	if err != nil {
		return "", "", err
	}
	defer record.Close()
	var entry struct {
		Brief string `json:"brief"`
		Hash  string `json:"scene_sha256"`
	}
	if err := json.NewDecoder(io.LimitReader(record, 16<<20)).Decode(&entry); err != nil {
		return "", "", err
	}
	original, err := os.Open(source)
	if err != nil {
		return "", "", err
	}
	defer original.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, original); err != nil {
		return "", "", err
	}
	if entry.Hash != fmt.Sprintf("%x", hash.Sum(nil)) || entry.Brief == "" {
		return "", "", fmt.Errorf("the model receipt does not match the original scene at %s", source)
	}
	return entry.Brief, path, nil
}
