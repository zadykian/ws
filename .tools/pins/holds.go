package main

// holds are the pins that make pins leaves alone, by pin ID, each with its reason, which the
// pull request's body prints.
var holds = map[string]string{
	"fresh/deb.fresh": "its version holds the .deb's revision and its URL a written-out tag, " +
		"until #2380 moves Fresh to mise",
	"lazygit-schema": "it follows the lazygit that Ubuntu's archive gives the guests",
}
