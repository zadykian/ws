// Package probe holds the probes that two of ws's e2e packages run. Each is a function that builds
// on linux and darwin, and takes what differs between the two sides as its arguments. A probe only
// reads, and returns nil where what it reads holds, else an error that prints got and want.
package probe
