package conformance

import "fmt"

// Trigram describes one row of the Bagua table.
type Trigram struct {
	Glyph   string
	Name    string
	Bits    string
	Code    int
	Meaning string
	Act     string
}

// Trigrams is the canonical Bagua table (SPEC.md).
var Trigrams = []Trigram{
	{"☰", "qian", "111", 7, "full-triad-oracle", "synthesize"},
	{"☱", "dui", "110", 6, "structural-policy", "validate"},
	{"☲", "li", "101", 5, "evidenced-policy", "ground"},
	{"☳", "zhen", "100", 4, "policy-boundary", "act"},
	{"☴", "xun", "011", 3, "typed-claim", "tension"},
	{"☵", "kan", "010", 2, "ontology-only", "uncertainty"},
	{"☶", "gen", "001", 1, "epistemic-only", "halt"},
	{"☷", "kun", "000", 0, "ungrounded-prose", "eof"},
}

// LookupTrigram finds a trigram by name.
func LookupTrigram(name string) (Trigram, bool) {
	for _, t := range Trigrams {
		if t.Name == name {
			return t, true
		}
	}
	return Trigram{}, false
}

// Tag returns the greppable form [bagua:<trigram>:<bits>:<code>:<meaning>:<act>].
func (t Trigram) Tag() string {
	return fmt.Sprintf("[bagua:%s:%s:%d:%s:%s]", t.Name, t.Bits, t.Code, t.Meaning, t.Act)
}

// Bagua is the canonical JSON object.
type Bagua struct {
	V            int    `json:"v"`
	Trigram      string `json:"trigram"`
	Bits         string `json:"bits"`
	Code         int    `json:"code"`
	Meaning      string `json:"meaning"`
	Act          string `json:"act"`
	EvidenceTier string `json:"evidence_tier"`
	EvidenceRank int    `json:"evidence_rank"`
	ParetoParity bool   `json:"pareto_parity"`
	Holds        bool   `json:"holds"`
	Byte         int    `json:"byte"`
}

// OracleByte computes code + evidence_rank*8 + (parity?64:0) + (holds?128:0).
func OracleByte(code, rank int, parity, holds bool) int {
	b := code + rank*8
	if parity {
		b += 64
	}
	if holds {
		b += 128
	}
	return b
}

// NewBagua builds the canonical object for a trigram name.
func NewBagua(name string, rank int, parity, holds bool) Bagua {
	t, _ := LookupTrigram(name)
	return Bagua{
		V: 1, Trigram: t.Name, Bits: t.Bits, Code: t.Code, Meaning: t.Meaning, Act: t.Act,
		EvidenceTier: "eval", EvidenceRank: rank, ParetoParity: parity, Holds: holds,
		Byte: OracleByte(t.Code, rank, parity, holds),
	}
}

// Tag returns the greppable tag for the object.
func (b Bagua) Tag() string {
	return fmt.Sprintf("[bagua:%s:%s:%d:%s:%s]", b.Trigram, b.Bits, b.Code, b.Meaning, b.Act)
}

// SelectBagua picks the report annotation. Defensive beats forward:
// any failure -> xun, else any check that could not run -> kan, else li.
func SelectBagua(checks []Check) Bagua {
	fail, blocked := false, false
	for _, c := range checks {
		switch c.Status {
		case StatusFail:
			fail = true
		case StatusSkip:
			if !c.Optional {
				blocked = true
			}
		}
	}
	switch {
	case fail:
		return NewBagua("xun", 0, false, false)
	case blocked:
		return NewBagua("kan", 0, false, false)
	default:
		return NewBagua("li", 0, true, true)
	}
}
