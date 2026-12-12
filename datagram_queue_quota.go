package task

// Attach registers one flow with its per-datagram byte limit on a queue.
func (b *DatagramQueueBook) Attach(queueID, flow string, maxBytes int) (FlowView, error) {
	return FlowView{}, errNotImplemented
}

// Flow returns one flow attached to a queue generation.
func (b *DatagramQueueBook) Flow(queueID, flow string) (FlowView, bool) {
	return FlowView{}, false
}

// Flows lists the flows attached to one queue generation.
func (b *DatagramQueueBook) Flows(queueID string) []FlowView {
	return nil
}

// Outstanding reports the number of enqueued datagram batches of one queue.
func (b *DatagramQueueBook) Outstanding(queueID string) int {
	return 0
}
