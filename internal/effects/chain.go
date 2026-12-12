package effects

import "strconv"

// Chain is an ordered list of effects. The list is the processing order.
type Chain struct {
	Nodes []Node `json:"nodes"`
}

// Node is one effect in a Chain, with everything needed to play it.
type Node struct {
	ID     string   `json:"id"`
	Kind   string   `json:"kind"`
	Bypass bool     `json:"bypass"`
	Params Params   `json:"params"`
	EQ     EQParams `json:"eq"`
}

// Kind names an effect's type. It is a string so a settings file can carry a
// kind this version does not know yet.
type Kind = string

// KindStrip is the channel strip and KindEQ the digital seven-band EQ.
const (
	KindStrip = "strip"
	KindEQ    = "eq"
)

// DefaultChain returns a chain with one bypassed strip at its defaults.
func DefaultChain() Chain {
	return Chain{Nodes: []Node{{
		ID:     "strip-1",
		Kind:   KindStrip,
		Bypass: true,
		Params: Default(),
	}}}
}

// Validate returns a chain that is safe to play. Unknown kinds and repeated
// IDs are dropped, a missing ID is made from its position, and a strip whose
// Params are the zero value is treated as an empty node: the bypassed defaults
// take its place rather than a filter with every field at zero. An EQ node is
// clamped and is never forced to bypass.
func (c Chain) Validate() Chain {
	out := Chain{Nodes: make([]Node, 0, len(c.Nodes))}
	seen := make(map[string]bool, len(c.Nodes))
	for i, n := range c.Nodes {
		prefix := ""
		switch n.Kind {
		case KindStrip:
			prefix = "strip-"
		case KindEQ:
			prefix = "eq-"
		default:
			// A kind this version no longer knows is dropped silently, so an
			// old settings file still loads the rest of its chain.
			continue
		}
		id := n.ID
		if id == "" {
			id = prefix + strconv.Itoa(i+1)
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		switch n.Kind {
		case KindStrip:
			if n.Params == (Params{}) {
				n.Params = Default()
				n.Bypass = true
			}
		case KindEQ:
			// An EQ node is never forced to bypass: its zero value is already
			// a neutral curve, and an old file that carries no "eq" object
			// must still play that node silently rather than dropping it.
			n.EQ = n.EQ.Clamp()
		}
		n.ID = id
		out.Nodes = append(out.Nodes, n)
	}
	return out
}

// Sanitize validates the chain and clamps each node's parameters for a sample
// rate. Unknown kinds and duplicates disappear here, so the audio path never
// has to guess what a node means.
func (c Chain) Sanitize(sampleRate float64) Chain {
	c = c.Validate()
	out := Chain{Nodes: make([]Node, len(c.Nodes))}
	for i, n := range c.Nodes {
		switch n.Kind {
		case KindEQ:
			n.EQ = n.EQ.Sanitize(sampleRate)
		default:
			n.Params = n.Params.Sanitize(sampleRate)
		}
		out.Nodes[i] = n
	}
	return out
}
