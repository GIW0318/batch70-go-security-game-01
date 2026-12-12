package task

// Open registers one mix voice generation with its channel-unit capacity.
func (b *AudioMixBook) Open(voiceID string, generation uint64, capacity int) (VoiceView, error) {
	return VoiceView{}, errNotImplemented
}

// Attach registers one channel strip with a unit width on a voice.
func (b *AudioMixBook) Attach(voiceID, channel string, width int) (ChannelView, error) {
	return ChannelView{}, errNotImplemented
}

// Commit occupies channel units of one channel strip on a voice.
func (b *AudioMixBook) Commit(voiceID, channel string, occupancy uint64, units int) (OccupancyView, error) {
	return OccupancyView{}, errNotImplemented
}

// Rollback releases one occupied occupancy and returns its channel units.
func (b *AudioMixBook) Rollback(voiceID string, occupancy uint64) error {
	return errNotImplemented
}

// Retire marks one mix voice as retired and writes its tombstone.
func (b *AudioMixBook) Retire(voiceID string) error {
	return errNotImplemented
}

// Retired reports whether one mix voice has been retired.
func (b *AudioMixBook) Retired(voiceID string) bool {
	return false
}
