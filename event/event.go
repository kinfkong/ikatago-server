package event

const (
	// EventFRPPortChanged the event for qr link deleted. Publish: (host, port)
	EventFRPPortChanged = "EventFRPPortChanged"
	// EventCommandReady the cmd is ready
	EventCommandReady = "EventCommandReady"
	// EventRunningCommandStatusChanged the changed
	EventRunningCommandStatusChanged = "EventRunningCommandStatusChanged"
	// EventCommandStdoutOutput the stderr output
	EventCommandStderrOutput = "EventCommandStderrOutput"
)
