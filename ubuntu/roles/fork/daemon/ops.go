package daemon

// operations returns every operation of the service.
func operations() []Operation {
	return []Operation{createOp(), execOp(), listOp(), pruneOp(), reloadOp(), removeOp(), semListOp(), semRunOp(), startOp(), stopOp()}
}
