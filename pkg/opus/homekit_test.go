package opus

import (
	"testing"

	"github.com/pion/rtp"
)

// toc: the first byte of an Opus packet (RFC 6716, 3.1): config, stereo, frame count code.
func toc(config, code byte) byte { return config<<3 | code }

func packets(rtpTime byte, payloads ...[]byte) []*rtp.Packet {
	var got []*rtp.Packet
	handler := RepackToHAP(rtpTime, func(pkt *rtp.Packet) { got = append(got, pkt) })
	for i, payload := range payloads {
		handler(&rtp.Packet{Header: rtp.Header{SequenceNumber: uint16(i), Timestamp: uint32(i) * 960}, Payload: payload})
	}
	return got
}

func TestRepackToHAPStampsWhatThePacketHolds(t *testing.T) {
	ffmpeg := []byte{toc(9, 0), 1, 2, 3}    // SILK WB, one 20 ms frame: what FFmpeg makes
	xiaomi := []byte{toc(10, 0), 1, 2, 3}   // SILK WB, one 40 ms frame
	twoCELT := []byte{toc(23, 1), 1, 2, 3}  // CELT WB, two 20 ms frames
	three := []byte{toc(9, 3), 0b1000_0011} // three 20 ms frames, as code 3

	// 16 kHz, as the accessory says: 320 a 20 ms.
	for name, c := range map[string]struct {
		payload []byte
		step    uint32
	}{"ffmpeg": {ffmpeg, 320}, "one 40 ms frame": {xiaomi, 640}, "two 20 ms frames": {twoCELT, 640}, "three frames": {three, 960}} {
		got := packets(20, c.payload, c.payload, c.payload)
		if len(got) != 3 {
			t.Fatalf("%s: %d packets", name, len(got))
		}
		for i, pkt := range got {
			if want := c.step * uint32(i+1); pkt.Timestamp != want {
				t.Errorf("%s: packet %d stamped %d, want %d", name, i, pkt.Timestamp, want)
			}
		}
	}

	// A time nobody packs for (30 ms) still gets HomeKit's clock, not RFC 7587's.
	if got := packets(30, ffmpeg, ffmpeg); len(got) != 2 || got[1].Timestamp != 640 {
		t.Errorf("30 ms: %+v", got)
	}
}

func TestRepackToHAPJoinsFrames(t *testing.T) {
	frame := []byte{toc(9, 0), 7, 7, 7}
	for rtpTime, frames := range map[byte]int{40: 2, 60: 3} {
		var in [][]byte
		for i := 0; i < frames*2; i++ {
			in = append(in, frame)
		}
		got := packets(rtpTime, in...)
		if len(got) != 2 {
			t.Fatalf("%d ms: %d packets from %d frames", rtpTime, len(got), len(in))
		}
		for i, pkt := range got {
			if pkt.Payload[0]&0b11 != 3 || int(pkt.Payload[1]&0b0011_1111) != frames || pkt.Payload[1]&0b1000_0000 == 0 {
				t.Errorf("%d ms: packet %d is not %d frames of any size: % x", rtpTime, i, frames, pkt.Payload[:2])
			}
			if want := uint32(i+1) * uint32(frames) * 320; pkt.Timestamp != want {
				t.Errorf("%d ms: packet %d stamped %d, want %d", rtpTime, i, pkt.Timestamp, want)
			}
			// the frames' sizes (all but the last), then the frames
			if want := 2 + (frames - 1) + frames*3; len(pkt.Payload) != want {
				t.Errorf("%d ms: packet %d is %d bytes, want %d", rtpTime, i, len(pkt.Payload), want)
			}
		}
	}
}
