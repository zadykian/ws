//go:build release

package setup

import _ "embed" // for the tree below

// embedded is the commit's tree, which .tools/build writes for a release's build and removes after
// it. The build fails where the file is missing, so no release's ws lacks its tree.
//
//go:embed embedded/tree.tar.gz
var embedded []byte
