package main

import "context"


// Provider defines the behavior required of every LLM provider supported by Waypoint
type Provider interface {
	complete(
		ctx context.Context,
		messages []Message,
	) (reply, error)
}

var _ Provider = adapter{}
