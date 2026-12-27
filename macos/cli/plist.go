package cli

import (
	"encoding/xml"
	"strconv"
)

// plistNode is a value of a plist, or a key of a dictionary. A value that is missing is the zero
// node, whose text, items and number are empty too.
type plistNode struct {
	XMLName xml.Name
	Text    string      `xml:",chardata"`
	Items   []plistNode `xml:",any"`
}

// plistTop returns the top dictionary of the plist.
func plistTop(data []byte) (plistNode, error) {
	var p struct {
		Dict plistNode `xml:"dict"`
	}
	err := xml.Unmarshal(data, &p)
	return p.Dict, err
}

// at returns the dictionary's value of key.
func (n plistNode) at(key string) plistNode {
	for i := 0; i+1 < len(n.Items); i += 2 {
		if n.Items[i].XMLName.Local == "key" && n.Items[i].Text == key {
			return n.Items[i+1]
		}
	}
	return plistNode{}
}

// number returns an integer's value, and 0 for any other node.
func (n plistNode) number() int64 {
	i, err := strconv.ParseInt(n.Text, 10, 64)
	if err != nil {
		return 0
	}
	return i
}
