// Package dtb reads the flattened device tree (dtb.bin) that ships with the
// device firmware and turns it into the handful of facts the framework needs:
// panel geometry, rotation, framebuffer layout, where the vendor files live.
//
// The parser is pure Go and only uses the standard library, so it works in
// every build mode (cgo or not) and can be unit tested off-device.
package dtb

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

const (
	fdtMagic = 0xd00dfeed

	fdtBeginNode = 1
	fdtEndNode   = 2
	fdtProp      = 3
	fdtNop       = 4
	fdtEnd       = 9

	// maxDepth keeps a corrupt blob from exhausting the stack.
	maxDepth = 64
)

// Errors returned by Parse. Use errors.Is to test for them.
var (
	ErrBadMagic    = errors.New("dtb: bad magic (not a flattened device tree)")
	ErrTruncated   = errors.New("dtb: truncated or corrupt blob")
	ErrUnsupported = errors.New("dtb: unsupported format version")
)

// Prop is one property of a node. Value is the raw big-endian payload.
type Prop struct {
	Name  string
	Value []byte
}

// Node is one node of the tree.
type Node struct {
	Name     string // full name, including the unit address ("uart@18818300")
	Parent   *Node
	Props    []Prop
	Children []*Node
}

// Tree is a parsed device tree.
type Tree struct {
	Root *Node
}

// Parse decodes a flattened device tree blob.
func Parse(data []byte) (*Tree, error) {
	be := binary.BigEndian
	if len(data) < 4 || be.Uint32(data) != fdtMagic {
		return nil, ErrBadMagic
	}
	if len(data) < 40 {
		return nil, fmt.Errorf("%w: header", ErrTruncated)
	}
	total := int(be.Uint32(data[4:]))
	offStruct := int(be.Uint32(data[8:]))
	offStrings := int(be.Uint32(data[12:]))
	version := be.Uint32(data[20:])
	lastComp := be.Uint32(data[24:])
	sizeStrings := int(be.Uint32(data[32:]))
	sizeStruct := int(be.Uint32(data[36:]))

	if version < 16 {
		return nil, fmt.Errorf("%w: version %d (need >= 16)", ErrUnsupported, version)
	}
	if lastComp > 17 {
		return nil, fmt.Errorf("%w: last_comp_version %d", ErrUnsupported, lastComp)
	}
	if total < 40 || total > len(data) {
		return nil, fmt.Errorf("%w: totalsize %d, have %d bytes", ErrTruncated, total, len(data))
	}
	data = data[:total]
	if offStruct < 0 || sizeStruct < 0 || offStruct+sizeStruct > total ||
		offStrings < 0 || sizeStrings < 0 || offStrings+sizeStrings > total {
		return nil, fmt.Errorf("%w: block outside the blob", ErrTruncated)
	}
	structs := data[offStruct : offStruct+sizeStruct]
	strs := data[offStrings : offStrings+sizeStrings]

	var (
		root *Node
		cur  *Node
		pos  int
	)
	need := func(n int) error {
		if pos+n > len(structs) {
			return fmt.Errorf("%w: structure block ends early", ErrTruncated)
		}
		return nil
	}
	align4 := func(n int) int { return (n + 3) &^ 3 }
	depth := 0

	for {
		if err := need(4); err != nil {
			return nil, err
		}
		tok := be.Uint32(structs[pos:])
		pos += 4

		switch tok {
		case fdtBeginNode:
			end := bytes.IndexByte(structs[pos:], 0)
			if end < 0 {
				return nil, fmt.Errorf("%w: unterminated node name", ErrTruncated)
			}
			n := &Node{Name: string(structs[pos : pos+end]), Parent: cur}
			pos += align4(end + 1)
			if pos > len(structs) {
				return nil, fmt.Errorf("%w: node name padding", ErrTruncated)
			}
			if cur == nil {
				if root != nil {
					return nil, fmt.Errorf("%w: more than one root node", ErrTruncated)
				}
				root = n
			} else {
				cur.Children = append(cur.Children, n)
			}
			cur = n
			depth++
			if depth > maxDepth {
				return nil, fmt.Errorf("%w: nesting deeper than %d", ErrTruncated, maxDepth)
			}

		case fdtEndNode:
			if cur == nil {
				return nil, fmt.Errorf("%w: unbalanced end of node", ErrTruncated)
			}
			cur = cur.Parent
			depth--

		case fdtProp:
			if cur == nil {
				return nil, fmt.Errorf("%w: property outside a node", ErrTruncated)
			}
			if err := need(8); err != nil {
				return nil, err
			}
			l := int(be.Uint32(structs[pos:]))
			nameOff := int(be.Uint32(structs[pos+4:]))
			pos += 8
			if l < 0 || pos+l > len(structs) {
				return nil, fmt.Errorf("%w: property value", ErrTruncated)
			}
			if nameOff < 0 || nameOff >= len(strs) {
				return nil, fmt.Errorf("%w: property name offset", ErrTruncated)
			}
			e := bytes.IndexByte(strs[nameOff:], 0)
			if e < 0 {
				return nil, fmt.Errorf("%w: unterminated property name", ErrTruncated)
			}
			cur.Props = append(cur.Props, Prop{
				Name:  string(strs[nameOff : nameOff+e]),
				Value: structs[pos : pos+l : pos+l],
			})
			pos += align4(l)

		case fdtNop:

		case fdtEnd:
			if root == nil || cur != nil {
				return nil, fmt.Errorf("%w: unbalanced tree", ErrTruncated)
			}
			return &Tree{Root: root}, nil

		default:
			return nil, fmt.Errorf("%w: unknown token 0x%x", ErrTruncated, tok)
		}
	}
}

// baseName strips the unit address: "uart@18818300" -> "uart".
func baseName(s string) string {
	if i := strings.IndexByte(s, '@'); i >= 0 {
		return s[:i]
	}
	return s
}

// Find returns the node at an absolute path such as "/hcrtos/rotate", or nil.
// A path element without a unit address also matches a node that has one, so
// "/soc/usb" finds "usb@18844000" (the first one in tree order). An exact
// match always wins over a base-name match.
func (t *Tree) Find(path string) *Node {
	if t == nil || t.Root == nil {
		return nil
	}
	n := t.Root
	for _, el := range strings.Split(strings.Trim(path, "/"), "/") {
		if el == "" {
			continue
		}
		if n = n.Child(el); n == nil {
			return nil
		}
	}
	return n
}

// Child returns the child called name (exact match first, then ignoring the
// unit address), or nil.
func (n *Node) Child(name string) *Node {
	if n == nil {
		return nil
	}
	for _, c := range n.Children {
		if c.Name == name {
			return c
		}
	}
	if strings.IndexByte(name, '@') >= 0 {
		return nil
	}
	for _, c := range n.Children {
		if baseName(c.Name) == name {
			return c
		}
	}
	return nil
}

// ChildrenNamed returns every child whose name, ignoring the unit address,
// is name (e.g. all "usb@..." nodes), in tree order.
func (n *Node) ChildrenNamed(name string) []*Node {
	if n == nil {
		return nil
	}
	var out []*Node
	for _, c := range n.Children {
		if c.Name == name || baseName(c.Name) == name {
			out = append(out, c)
		}
	}
	return out
}

// Bytes returns the raw value of a property. The bool is false when the
// property does not exist.
func (n *Node) Bytes(name string) ([]byte, bool) {
	if n == nil {
		return nil, false
	}
	// The last definition wins, as in a merged tree.
	for i := len(n.Props) - 1; i >= 0; i-- {
		if n.Props[i].Name == name {
			return n.Props[i].Value, true
		}
	}
	return nil, false
}

// Has reports whether the property exists (boolean properties such as
// "interrupt-controller" have an empty value).
func (n *Node) Has(name string) bool {
	_, ok := n.Bytes(name)
	return ok
}

// Cells decodes a property made of 32-bit cells.
func (n *Node) Cells(name string) ([]uint32, bool) {
	b, ok := n.Bytes(name)
	if !ok || len(b)%4 != 0 {
		return nil, false
	}
	out := make([]uint32, len(b)/4)
	for i := range out {
		out[i] = binary.BigEndian.Uint32(b[i*4:])
	}
	return out, true
}

// Uint32 returns the first cell of a property.
func (n *Node) Uint32(name string) (uint32, bool) {
	c, ok := n.Cells(name)
	if !ok || len(c) == 0 {
		return 0, false
	}
	return c[0], true
}

// Int returns the first cell as an int, or def when it is missing.
func (n *Node) Int(name string, def int) int {
	if v, ok := n.Uint32(name); ok {
		return int(v)
	}
	return def
}

// String returns a NUL-terminated string property.
func (n *Node) String(name string) (string, bool) {
	b, ok := n.Bytes(name)
	if !ok {
		return "", false
	}
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b), true
}

// Strings returns a string-list property ("a\0b\0").
func (n *Node) Strings(name string) ([]string, bool) {
	b, ok := n.Bytes(name)
	if !ok {
		return nil, false
	}
	b = bytes.TrimSuffix(b, []byte{0})
	if len(b) == 0 {
		return nil, true
	}
	return strings.Split(string(b), "\x00"), true
}

// Enabled reports whether the node is in use: no status property, or one that
// says "okay" (or the older "ok"). A nil node is not enabled.
func (n *Node) Enabled() bool {
	if n == nil {
		return false
	}
	s, ok := n.String("status")
	return !ok || s == "okay" || s == "ok"
}
