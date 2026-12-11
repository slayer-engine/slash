package edits

import (
	"bytes"
	"fmt"

	"github.com/slayer-engine/slash/rash/setdoc"
)

// sceneSuffix ends the name of each copy of a scene in the scenes folder.
const sceneSuffix = ".yaml"

// scenePath is where the copy of the scene with hash is kept.
func scenePath(hash string) string {
	return ScenesFolder + "/" + hash + sceneSuffix
}

// shelve stores the copy of document under its hash.
func (session *Session) shelve(document *setdoc.Document) error {
	hash := document.Hash()
	err := session.store.Write(scenePath(hash), document.Bytes())
	if err != nil {
		return fmt.Errorf("rash/edits: the scene %s could not be stored, "+
			"which was needed to give it back: %w", hash, err)
	}
	return nil
}

// writeFile makes data the scene file.
func (session *Session) writeFile(data []byte) error {
	if err := session.store.Write(SceneFile, data); err != nil {
		return fmt.Errorf("rash/edits: the scene file could not be "+
			"written, which was needed to show the scene in hand: %w", err)
	}
	return nil
}

// place stores the copy of document and makes it the scene file.
func (session *Session) place(document *setdoc.Document) error {
	if err := session.shelve(document); err != nil {
		return err
	}
	return session.writeFile(document.Bytes())
}

// recall reads the copy of the scene with hash back. It refuses bytes
// that are not a scene, and bytes that do not hash to the name they were
// kept under.
func (session *Session) recall(hash string) (*setdoc.Document, error) {
	data, err := session.store.Read(scenePath(hash))
	if err != nil {
		return nil, fmt.Errorf("rash/edits: the scene %s could not be "+
			"read back, which was needed to give it: %w", hash, err)
	}
	document, err := setdoc.NewDocument(session.document.Name(), data)
	if err != nil {
		return nil, fmt.Errorf("rash/edits: the stored scene %s will "+
			"not read as a scene: %w", hash, err)
	}
	if got := document.Hash(); got != hash {
		return nil, fmt.Errorf("rash/edits: the stored scene %s holds "+
			"the scene %s, and the scene it is named for was needed", hash, got)
	}
	return document, nil
}

// moveTo makes the stored scene with hash the scene in hand, writes it
// to the scene file and records event on turn. The session changes only
// when every write has been made.
func (session *Session) moveTo(hash, event string, turn *Turn) error {
	document, err := session.recall(hash)
	if err != nil {
		return err
	}
	if err := session.writeFile(document.Bytes()); err != nil {
		return err
	}
	if err := session.mark(event, turn); err != nil {
		return err
	}
	session.document = document
	return nil
}

// begin writes the scene in hand, as the scene file and as its copy,
// and records the start.
func (session *Session) begin() error {
	if err := session.place(session.document); err != nil {
		return err
	}
	hash := session.document.Hash()
	return session.log(newStart(session.stamp(), session.agreement, hash))
}

// differs says data is not the bytes of the scene in hand.
func (session *Session) differs(data []byte) bool {
	return !bytes.Equal(data, session.document.Bytes())
}

// recordByHand stores the copy of document, which a person put in the
// scene file, and records the change from the scene in hand to it.
func (session *Session) recordByHand(document *setdoc.Document) error {
	if err := session.shelve(document); err != nil {
		return err
	}
	before, after := session.document.Hash(), document.Hash()
	return session.log(newHand(session.stamp(), before, after))
}
