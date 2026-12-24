package model

import (
	"testing"

	"gopkg.in/yaml.v3"
)

// TestSetStrRoundTrip : une valeur multiligne dont la première ligne commence par une tabulation reste
// relisible après écriture (setStr, création ou remplacement) et dans translationNode.
func TestSetStrRoundTrip(t *testing.T) {
	cases := []string{"a", "a\n\tb", "\tA\nb", "\n\tb", "\tA", "x\ny\n", "  A\nb", "\t\tA\n\tb\n", "a\n"}
	for _, val := range cases {
		for _, existing := range []bool{false, true} {
			m := &yaml.Node{Kind: yaml.MappingNode}
			if existing {
				setStr(m, "k", "ancien", false, nil)
			}
			setStr(m, "k", val, false, nil)
			b, err := yaml.Marshal(m)
			if err != nil {
				t.Fatalf("%q : %v", val, err)
			}
			var out map[string]string
			if err := yaml.Unmarshal(b, &out); err != nil {
				t.Fatalf("%q (existant %v) : relecture impossible : %v\n%s", val, existing, err, b)
			}
			if out["k"] != val {
				t.Errorf("%q (existant %v) : relu %q\n%s", val, existing, out["k"], b)
			}
		}
		for _, review := range []bool{false, true} {
			n := translationNode(Translation{Text: val, Review: review})
			doc := &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{scalarNode("k", "!!str"), n}}
			b, err := yaml.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			var out map[string]yaml.Node
			if err := yaml.Unmarshal(b, &out); err != nil {
				t.Fatalf("traduction %q : %v\n%s", val, err, b)
			}
			v := out["k"]
			got := v.Value
			if review {
				var tr struct{ Text string }
				if err := v.Decode(&tr); err != nil {
					t.Fatal(err)
				}
				got = tr.Text
			}
			if got != val {
				t.Errorf("traduction %q (revue %v) : relu %q\n%s", val, review, got, b)
			}
		}
	}
}
