package main

import yaml "gopkg.in/yaml.v3"

// sceneEncoder writes a set mapping as the YAML text the reader checks.
// Production uses yamlEncoder; the tests give a generated mock to reach
// the refusal a set that cannot be encoded earns.
type sceneEncoder interface {
	// Marshal is yaml.Marshal.
	Marshal(value any) ([]byte, error)
}

// yamlEncoder is sceneEncoder on gopkg.in/yaml.v3.
type yamlEncoder struct{}

// Marshal is yaml.Marshal.
func (yamlEncoder) Marshal(value any) ([]byte, error) {
	return yaml.Marshal(value)
}

// encoder is the encoder rash writes sets with. Only a test replaces it.
var encoder sceneEncoder = yamlEncoder{}

// schemaBook finds, shrinks and grounds the set schema rash teaches the
// model. Production uses ownSchemas; the tests give a generated mock to
// reach the failures a good schema never has.
type schemaBook interface {
	// Source is the schema text in the checkout at root.
	Source(root string) ([]byte, error)
	// Compact is the schema cut down to what a model can take.
	Compact(raw []byte) ([]byte, error)
	// Ground is the schema cut into the fragments the local author
	// quotes.
	Ground(raw []byte) ([]authorSchemaFragment, error)
}

// ownSchemas is schemaBook on rash's own schema functions.
type ownSchemas struct{}

// Source is readSchemaSource.
func (ownSchemas) Source(root string) ([]byte, error) {
	return readSchemaSource(root)
}

// Compact is compactSchema.
func (ownSchemas) Compact(raw []byte) ([]byte, error) {
	return compactSchema(raw)
}

// Ground is authorSchemaGrounding.
func (ownSchemas) Ground(raw []byte) ([]authorSchemaFragment, error) {
	return authorSchemaGrounding(raw)
}

// schemas is the schema book rash opens a session with. Only a test
// replaces it.
var schemas schemaBook = ownSchemas{}

// serverBook gives rash the model it asks and the readier that brings
// its server up. Production uses ownServers; the tests give a generated
// mock so no test opens a connection.
type serverBook interface {
	// Model is the model that answers for the target.
	Model(target rashTarget) Modeller
	// Readier is the readier that runs hooks in the directory.
	Readier(directory string) Readier
}

// ownServers is serverBook on rash's own models and readier.
type ownServers struct{}

// Model is newModeller.
func (ownServers) Model(target rashTarget) Modeller {
	return newModeller(target)
}

// Readier is a localReadier in the directory.
func (ownServers) Readier(directory string) Readier {
	return localReadier{directory: directory}
}

// servers is the server book rash opens a session with. Only a test
// replaces it.
var servers serverBook = ownServers{}
