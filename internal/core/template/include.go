package template

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"go.yaml.in/yaml/v3"

	"github.com/sanlilab/localspace/internal/contract"
)

// includedFile is what a file named in include holds: external parts, and nothing else for now.
type includedFile struct {
	External map[string]External `yaml:"external"`
}

// problemIn is a problem at line of file, an included file.
func problemIn(file string, line int, message string) contract.Problem {
	return contract.Problem{File: file, Line: line, Message: message}
}

// includedUnknown is the decoder's message for a key that an included file may not have.
var includedUnknown = regexp.MustCompile(`^line (\d+): field (\S+) not found in type template\.includedFile$`)

// applyIncludes lays the external parts of the files in include under the template's own, field by field: a field
// the template gives replaces the included one, and its attrs add to the included attrs. It replaces External with
// the result and records which nodes came from an included file, so that a problem reports that file's path.
func (c *checker) applyIncludes() {
	if len(c.t.Include) == 0 {
		return
	}

	root := c.root.Content[0]
	parts := &partSet{byName: map[string]*yaml.Node{}}

	if c.origin == nil {
		c.origin = map[*yaml.Node]string{}
	}

	for i, p := range c.t.Include {
		if p == "" {
			c.addf([]string{"include", strconv.Itoa(i)}, "an include needs the path of a file")

			continue
		}

		path := Path(filepath.Dir(c.file), p)
		if ext := c.readIncluded([]string{"include", strconv.Itoa(i)}, path); ext != nil {
			parts.lay(c, ext)
		}
	}

	if own := valueOf(root, "external"); own != nil {
		parts.lay(c, own)
	}

	merged := parts.mapping()
	setValue(root, "external", merged)

	c.t.External = nil
	_ = merged.Decode(&c.t.External) // every type error was reported where the node was read
}

// readIncluded reads the file at path, which the include at at names, and returns its external mapping; nil when the
// file has none or cannot be used. Every problem in it is reported with the file's path and line.
func (c *checker) readIncluded(at []string, path string) *yaml.Node {
	src, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		c.addf(at, "no file %s to include", path)

		return nil
	}

	if err != nil {
		c.addf(at, "cannot read %s: %v", path, err)

		return nil
	}

	var doc yaml.Node
	if err = yaml.Unmarshal(src, &doc); err != nil {
		c.in = path
		c.addDecodeError(err.Error())
		c.in = ""

		return nil
	}

	c.in = path
	defer func() { c.in = "" }()

	var f includedFile

	dec := yaml.NewDecoder(bytes.NewReader(src))
	dec.KnownFields(true)

	err = dec.Decode(&f)

	var typeErr *yaml.TypeError

	switch {
	case errors.Is(err, io.EOF):
		c.addf(at, "%s is empty", path)

		return nil
	case errors.As(err, &typeErr):
		for _, msg := range typeErr.Errors {
			c.addIncludedError(msg)
		}
	case err != nil:
		c.addDecodeError(err.Error())

		return nil
	}

	c.markOrigin(&doc, path)

	return valueOf(doc.Content[0], "external")
}

// addIncludedError records a decoder message about an included file.
func (c *checker) addIncludedError(msg string) {
	if m := includedUnknown.FindStringSubmatch(msg); m != nil {
		line, _ := strconv.Atoi(m[1])
		c.report.Problems = append(c.report.Problems, problemIn(c.in, line,
			fmt.Sprintf("an included file holds external parts only, not %q", m[2])))

		return
	}

	c.addDecodeError(msg)
}

// markOrigin records that n and every node under it were read from file.
func (c *checker) markOrigin(n *yaml.Node, file string) {
	c.origin[n] = file

	for _, child := range n.Content {
		c.markOrigin(child, file)
	}
}

// partSet is external parts, as YAML mappings, in the order they first came.
type partSet struct {
	keys   []*yaml.Node
	byName map[string]*yaml.Node
}

// lay puts the parts of mapping over the parts of the set.
func (s *partSet) lay(c *checker, mapping *yaml.Node) {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		name := mapping.Content[i].Value

		base, ok := s.byName[name]
		if !ok {
			s.keys = append(s.keys, mapping.Content[i])
		}

		s.byName[name] = c.overlay(base, mapping.Content[i+1], "attrs")
	}
}

// mapping is the parts as one mapping node.
func (s *partSet) mapping() *yaml.Node {
	out := &yaml.Node{Kind: yaml.MappingNode}

	for _, key := range s.keys {
		out.Content = append(out.Content, key, s.byName[key.Value])
	}

	return out
}

// overlay is mapping over laid on mapping base: each field over gives replaces the one of base, except the field
// named merge, whose mappings merge by name. The nodes keep the position and the file they were read at; the result
// is at those of over.
func (c *checker) overlay(base, over *yaml.Node, merge string) *yaml.Node {
	if base == nil || base.Kind != yaml.MappingNode || over.Kind != yaml.MappingNode {
		return over
	}

	out := &yaml.Node{Kind: yaml.MappingNode, Line: over.Line, Column: over.Column}
	out.Content = append(out.Content, base.Content...)
	c.origin[out] = c.origin[over]

	for i := 0; i+1 < len(over.Content); i += 2 {
		key, value := over.Content[i], over.Content[i+1]

		if old := valueOf(out, key.Value); old != nil && key.Value == merge {
			value = c.overlay(old, value, "")
		}

		setValueAt(out, key, value)
	}

	return out
}

// setValueAt sets the value of key in mapping, replacing the key and its value when there is one.
func setValueAt(mapping, key, value *yaml.Node) {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key.Value {
			mapping.Content[i], mapping.Content[i+1] = key, value

			return
		}
	}

	mapping.Content = append(mapping.Content, key, value)
}

// setValue sets key of mapping to value, keeping the key's own node when there is one.
func setValue(mapping *yaml.Node, key string, value *yaml.Node) {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			mapping.Content[i+1] = value

			return
		}
	}

	mapping.Content = append(mapping.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Value: key, Line: value.Line, Column: value.Column}, value)
}
