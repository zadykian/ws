package cli

import (
	"context"
	"encoding/xml"
	"fmt"
	"path"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
)

// cidata refuses a path that is not the top of a FAT volume labelled CIDATA. cloud-init's NoCloud
// reads its user-data from the root of such a volume, vfat or iso9660 alone, and a Mac writes
// vfat.
func cidata(ctx context.Context, m effect.Machine, at string) error {
	const fix = "erase it as MS-DOS (FAT) named CIDATA"
	out, err := m.Run(ctx, "diskutil", "info", "-plist", at)
	if err != nil {
		return fmt.Errorf("%s is not a FAT volume labelled CIDATA, which the installer reads its answers from: "+
			"diskutil: %w: %s", at, err, fix)
	}
	v, err := plistStrings(out)
	if err != nil {
		return fmt.Errorf("cannot read diskutil's answer for %s: %w", at, err)
	}
	if v["FilesystemType"] != "msdos" || !strings.EqualFold(v["VolumeName"], "CIDATA") {
		return fmt.Errorf("%s is not a FAT volume labelled CIDATA, which the installer reads its answers from: %s",
			at, fix)
	}
	if top := v["MountPoint"]; top != path.Clean(at) {
		return fmt.Errorf("%s is inside volume %s: pass its top, %s", at, v["VolumeName"], top)
	}
	return nil
}

// plistStrings returns the string values of a plist's top dictionary by their keys.
func plistStrings(data []byte) (map[string]string, error) {
	var p struct {
		Dict struct {
			Items []struct {
				XMLName xml.Name
				Text    string `xml:",chardata"`
			} `xml:",any"`
		} `xml:"dict"`
	}
	if err := xml.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	values := map[string]string{}
	items := p.Dict.Items
	for i := 0; i+1 < len(items); i++ {
		if items[i].XMLName.Local == "key" && items[i+1].XMLName.Local == "string" {
			values[items[i].Text] = items[i+1].Text
		}
	}
	return values, nil
}
