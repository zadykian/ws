package daemon

// operations returns every operation of the service, a line each and by name. A later issue adds
// its own line, and no other.
func operations() []Operation {
	return []Operation{createOp(), execOp(), listOp(), pruneOp(), reloadOp(), removeOp(), semListOp(), semRunOp(), startOp(), stopOp()}
}
