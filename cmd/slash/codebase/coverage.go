package codebase

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"golang.org/x/tools/cover"
)

type Count struct {
	Hit, Total int
}

// String formats the measured fraction and statement counts.
func (count Count) String() string {
	if count.Total == 0 {
		return "no measured statements"
	}
	return fmt.Sprintf("%.1f%% (%d/%d statements)",
		100*float64(count.Hit)/float64(count.Total), count.Hit, count.Total)
}

// Add accumulates covered and total statements.
func (count *Count) Add(hit, total int) {
	count.Hit += hit
	count.Total += total
}

type Coverage struct {
	Package Count
	Symbols map[string]Count
	Types   map[string]Count
}

// For looks up a function's counts or the total across a type's methods.
func (coverage Coverage) For(symbol Symbol) Count {
	if symbol.Kind == Type {
		return coverage.Types[symbol.Name]
	}
	return coverage.Symbols[symbol.key()]
}

// ReadCoverage joins Go statement counts to their active source symbols.
// Package totals also include initialization blocks outside functions.
func (pkg Package) ReadCoverage(profile string) (Coverage, error) {
	profiles, err := cover.ParseProfiles(profile)
	if err != nil {
		return Coverage{}, err
	}
	tally := Coverage{Symbols: make(map[string]Count), Types: make(map[string]Count)}
	byFile := make(map[string][]Symbol)
	for _, symbol := range pkg.Symbols {
		if symbol.Kind != Type {
			byFile[symbol.File] = append(byFile[symbol.File], symbol)
		}
	}
	matched := false
	for _, profile := range profiles {
		name := filepath.ToSlash(profile.FileName)
		base, inPackage := strings.CutPrefix(name, pkg.Path+"/")
		if !inPackage || path.Base(base) != base {
			continue
		}
		matched = true
		file := path.Join(pkg.Dir, base)
		for _, block := range profile.Blocks {
			hit := 0
			if block.Count > 0 {
				hit = block.NumStmt
			}
			tally.Package.Add(hit, block.NumStmt)
			for _, symbol := range byFile[file] {
				if containsBlock(symbol, block) {
					count := tally.For(symbol)
					count.Add(hit, block.NumStmt)
					tally.Symbols[symbol.key()] = count
					if symbol.Member != "" {
						typeCount := tally.Types[symbol.Member]
						typeCount.Add(hit, block.NumStmt)
						tally.Types[symbol.Member] = typeCount
					}
					break
				}
			}
		}
	}
	if len(profiles) > 0 && !matched {
		return Coverage{}, fmt.Errorf("coverage profile has no blocks for %s", pkg.Path)
	}
	return tally, nil
}

// containsBlock checks that a coverage block fits within a declaration.
func containsBlock(symbol Symbol, block cover.ProfileBlock) bool {
	return (symbol.Start.Line < block.StartLine || symbol.Start.Line == block.StartLine &&
		symbol.Start.Column <= block.StartCol) &&
		(symbol.End.Line > block.EndLine || symbol.End.Line == block.EndLine &&
			symbol.End.Column >= block.EndCol)
}
