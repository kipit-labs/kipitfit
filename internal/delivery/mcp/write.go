package mcp

import "github.com/modelcontextprotocol/go-sdk/mcp"

func (t *tools) addWrites(srv *mcp.Server) {
	no, yes := false, true
	adds := func(name, title, description string) *mcp.Tool {
		return &mcp.Tool{Name: name, Title: title, Description: description,
			Annotations: &mcp.ToolAnnotations{DestructiveHint: &no, OpenWorldHint: &no}}
	}
	add(t, srv, adds("create_routine", "Create a routine",
		"Adds a routine after the person's others. Calling it twice adds two, and none can be deleted here."), t.createRoutine)
	update := adds("update_routine", "Change a routine",
		"Changes a routine. Only the fields given change, but exercises is the whole list: read the routine first. "+
			"The routine as it was is answered too, to put it back if need be.")
	update.Annotations.DestructiveHint, update.Annotations.IdempotentHint = &yes, true
	add(t, srv, update, t.updateRoutine)
	add(t, srv, adds("add_measurement", "Add a body measurement",
		"Adds the person's bodyweight, body fat or a length on a day. Calling it twice adds two, and none can be deleted here."), t.addMeasurement)
}
