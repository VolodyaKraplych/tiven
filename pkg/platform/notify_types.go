package platform

import "time"

// NotifyUrgency controls desktop notification priority.
type NotifyUrgency int

const (
	NotifyLow      NotifyUrgency = 0
	NotifyNormal   NotifyUrgency = 1
	NotifyCritical NotifyUrgency = 2
)

// Notification describes a native desktop notification.
type Notification struct {
	AppName    string
	ReplacesID uint32
	Icon       string
	Summary    string
	Body       string
	Urgency    NotifyUrgency
	Timeout    time.Duration
}

func (n Notification) timeoutMs() int {
	if n.Timeout <= 0 {
		return -1
	}
	return int(n.Timeout / time.Millisecond)
}
