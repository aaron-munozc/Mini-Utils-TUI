package tree

import (
	"fmt"
	"strings"
)

// --- SortMode Enum Implementation ---

type SortMode string

const (
	ModeName      SortMode = "name"
	ModeExtension SortMode = "extension"
	ModeSize      SortMode = "size"
	ModeModified  SortMode = "modified"
)

func (e *SortMode) String() string {
	return string(*e)
}

func (e *SortMode) Set(v string) error {
	switch strings.ToLower(v) {
	case string(ModeName), string(ModeExtension), string(ModeSize), string(ModeModified):
		*e = SortMode(strings.ToLower(v))
		return nil
	default:
		return fmt.Errorf("must be one of: name, extension, size, modified")
	}
}

func (e *SortMode) Type() string {
	return "sortMode"
}
