package opus

import (
	"github.com/AlexxIT/go2rtc/pkg/core"
	"github.com/pion/rtp"
)

// Some info about this magic:
// - Apple has no respect for RFC 7587 standard and using RFC 3550 for RTP timestamps
// - Apple can request packets with 20ms duration over LAN connection and 60ms over LTE
// - FFmpeg produce packets with 20ms duration by default and only one frame per packet
// - FFmpeg should use "-min_comp 0" option, so every packet will be same duration
// - Apple doesn't care about real sample rate of track
// - Apple only cares about proper timestamp based on REQUESTED sample rate

// RepackToHAP - convert standart RTP packet with OPUS to HAP packet
// We expect that:
// - incoming packet will be 20ms duration and only one frame per packet
// - outgouing packet will be 20ms or 60ms duration
// - incoming sample rate will be any (but not very big if we needs 60ms packets for output)
// - outgouing sample rate will be 16000
// https://github.com/AlexxIT/go2rtc/issues/667
func RepackToHAP(rtpTime byte, handler core.HandlerFunc) core.HandlerFunc {
	switch rtpTime {
	case 40:
		return repackToHAPFrames(2, handler)
	case 60:
		return repackToHAPFrames(3, handler)
	}
	// 20 ms, and whatever else a controller may ask for: every packet as it came, with the
	// timestamp HomeKit wants (the packet was passed on untouched before, on the clock of
	// RFC 7587, which a controller plays as silence).
	return repackToHAP20(handler)
}

// we using only one sample rate in the pkg/hap/camera/accessory.go
const (
	sampleRate  = 16000
	timestamp20 = sampleRate * 0.020
)

// samples16k - how long the packet is, in samples of the rate HomeKit was told (16 kHz):
// the frames in it (RFC 6716, 3.1 and 3.2) times the length of one. A packet that can't be
// read counts as 20 ms.
func samples16k(payload []byte) uint32 {
	if len(payload) == 0 {
		return timestamp20
	}
	frames := uint32(1)
	switch payload[0] & 0b11 {
	case 1, 2:
		frames = 2
	case 3:
		if len(payload) < 2 || payload[1]&0b0011_1111 == 0 {
			return timestamp20
		}
		frames = uint32(payload[1] & 0b0011_1111)
	}
	size := parseFrameSize(payload[0] >> 3)
	if size <= 0 {
		return timestamp20
	}
	return frames * uint32(size.Microseconds()) * sampleRate / 1_000_000
}

// repackToHAP20 - just fix RTP timestamp from RFC 7587 to RFC 3550.
// The timestamp moves on by what the packet really holds: 20 ms from FFmpeg, but a camera's
// own Opus may come 40 ms to a packet (Xiaomi), and stamped as 20 ms it plays at half speed.
func repackToHAP20(handler core.HandlerFunc) core.HandlerFunc {
	var timestamp uint32

	return func(pkt *rtp.Packet) {
		timestamp += samples16k(pkt.Payload)

		clone := *pkt
		clone.Timestamp = timestamp
		handler(&clone)
	}
}

// repackToHAPFrames - collect 20ms frames to single packet of 40ms (2 frames) or 60ms (3)
// thanks to @civita idea https://github.com/AlexxIT/go2rtc/pull/843
func repackToHAPFrames(frames byte, handler core.HandlerFunc) core.HandlerFunc {
	var sequence uint16
	var timestamp uint32

	var framesCount byte
	var framesSize []byte
	var framesData []byte

	return func(pkt *rtp.Packet) {
		framesData = append(framesData, pkt.Payload[1:]...)

		if framesCount++; framesCount < frames {
			if frameSize := len(pkt.Payload) - 1; frameSize >= 252 {
				b0 := 252 + byte(frameSize)&0b11
				framesSize = append(framesSize, b0, byte(frameSize/4)-b0)
			} else {
				framesSize = append(framesSize, byte(frameSize))
			}
			return
		}

		toc := pkt.Payload[0]

		payload := make([]byte, 2, 2+len(framesSize)+len(framesData))
		payload[0] = toc | 0b11           // code 3 (multiple frames per packet)
		payload[1] = 0b1000_0000 | frames // VBR, no padding, the frames
		payload = append(payload, framesSize...)
		payload = append(payload, framesData...)

		sequence++
		timestamp += uint32(frames) * timestamp20

		clone := *pkt
		clone.Payload = payload
		clone.SequenceNumber = sequence
		clone.Timestamp = timestamp
		handler(&clone)

		framesCount = 0
		framesSize = framesSize[:0]
		framesData = framesData[:0]
	}
}
