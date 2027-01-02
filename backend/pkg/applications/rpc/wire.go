package rpc

import "github.com/futrx-com/remote.futrx.com/pkg/applications"

// net/rpc requires exported argument and reply types, and carries an error
// only as a string. Each reply therefore has its own Error field, which keeps
// "the backend returned an error" distinct from "the call did not arrive".

type DescribeArgs struct{}

type DescribeReply struct {
	Descriptor applications.Descriptor
	Error      string
}

type InitArgs struct {
	Instance applications.Instance
}

type InitReply struct {
	Error string
}

type HandleArgs struct {
	Request applications.Request
	// MailBrokerID identifies the callback stream for this Handle call.
	MailBrokerID uint32
	// Secrets extends the same request-scoped channel for new SDKs. Old
	// binaries continue to use only the Plugin.Do mail method.
	Secrets bool
}

type HandleReply struct {
	Response applications.Response
	Error    string
}

// BindEventsArgs carries the broker stream backing the core-owned event
// runtime. The emitter itself cannot be encoded by net/rpc, so go-plugin's
// MuxBroker supplies a second RPC connection.
type BindEventsArgs struct {
	BrokerID uint32
}

type BindEventsReply struct {
	Error string
}

type EmitArgs struct {
	Publication applications.Publication
}

type EmitReply struct {
	Error string
}

type OnEventArgs struct {
	Event applications.Event
}

type OnEventReply struct {
	Error string
}
