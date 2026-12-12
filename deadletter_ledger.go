package task

// Batch returns one sealed dead letter batch of a queue.
func (b *DeadLetterBook) Batch(queue string, batch uint64) (BatchView, bool) {
	return BatchView{}, false
}

// Batches lists the sealed dead letter batches of one queue generation.
func (b *DeadLetterBook) Batches(queue string) []BatchView {
	return nil
}

// Outstanding reports the number of sealed batches of one queue.
func (b *DeadLetterBook) Outstanding(queue string) int {
	return 0
}

// Remaining reports the byte quota still available to one queue.
func (b *DeadLetterBook) Remaining(queue string) int {
	return 0
}
