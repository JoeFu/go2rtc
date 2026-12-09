package rtsp

import (
	"github.com/AlexxIT/go2rtc/pkg/core"
	"github.com/AlexxIT/go2rtc/pkg/h264"
	"github.com/AlexxIT/go2rtc/pkg/h265"
	"github.com/pion/rtp"
)

// What a packet of a picture is to a viewer that has seen nothing yet.
const (
	packetOther = iota // part of a picture that needs earlier ones, or the middle of any picture
	packetSets         // parameter sets and what else may come before a picture's first slice
	packetKey          // the first slice of a keyframe
)

// heldSets is how many packets of parameter sets are kept for the keyframe that may follow.
const heldSets = 16

// fromKeyframe passes a viewer nothing of a picture before the first slice of a keyframe, and
// the parameter sets right before that slice with it. A viewer that joins a stream between two
// keyframes gets pictures it cannot decode: FFmpeg before 8.0 makes grey pictures of H.265 ones.
func fromKeyframe(codec *core.Codec, handler core.HandlerFunc) core.HandlerFunc {
	var kind func(payload []byte) int

	switch {
	case codec.Name == core.CodecH264 && codec.IsRTP():
		kind = kindH264RTP
	case codec.Name == core.CodecH265 && codec.IsRTP():
		kind = kindH265RTP
	case codec.Name == core.CodecH264:
		kind = func(payload []byte) int { return kindWhole(h264.IsKeyframe(payload)) }
	case codec.Name == core.CodecH265:
		kind = func(payload []byte) int { return kindWhole(h265.IsKeyframe(payload)) }
	default:
		return handler
	}

	var open bool
	var held []*rtp.Packet

	return func(packet *rtp.Packet) {
		if open {
			handler(packet)
			return
		}

		switch kind(packet.Payload) {
		case packetKey:
			open = true
			for _, sets := range held {
				handler(sets)
			}
			held = nil
			handler(packet)
		case packetSets:
			if len(held) < heldSets {
				held = append(held, packet)
			}
		default:
			held = nil
		}
	}
}

func kindWhole(keyframe bool) int {
	if keyframe {
		return packetKey
	}
	return packetOther
}

// kindH264RTP: RFC 6184. A slice is its picture's first when first_mb_in_slice is 0, which is
// the first bit after the NAL unit's header being set.
func kindH264RTP(b []byte) int {
	if len(b) < 2 {
		return packetOther
	}

	switch t := b[0] & 0x1F; t {
	case 24: // STAP-A
		return kindUnits(b[1:], kindH264Unit)
	case 28: // FU-A
		if b[1]&0x80 == 0 || len(b) < 3 {
			return packetOther // not the unit's start
		}
		return kindH264(b[1]&0x1F, b[2])
	default:
		return kindH264(t, b[1])
	}
}

func kindH264Unit(b []byte) int {
	if len(b) < 2 {
		return packetOther
	}
	return kindH264(b[0]&0x1F, b[1])
}

func kindH264(naluType, next byte) int {
	switch naluType {
	case h264.NALUTypeIFrame:
		if next&0x80 != 0 {
			return packetKey
		}
	case h264.NALUTypeSEI, h264.NALUTypeSPS, h264.NALUTypePPS, h264.NALUTypeAUD:
		return packetSets
	}
	return packetOther
}

// kindH265RTP: RFC 7798. A slice is its picture's first when first_slice_segment_in_pic_flag,
// the first bit after the NAL unit's header of two bytes, is set.
func kindH265RTP(b []byte) int {
	if len(b) < 3 {
		return packetOther
	}

	switch t := (b[0] >> 1) & 0x3F; t {
	case 48: // AP
		return kindUnits(b[2:], kindH265Unit)
	case h265.NALUTypeFU:
		if b[2]&0x80 == 0 || len(b) < 4 {
			return packetOther // not the unit's start
		}
		return kindH265(b[2]&0x3F, b[3])
	default:
		return kindH265(t, b[2])
	}
}

func kindH265Unit(b []byte) int {
	if len(b) < 3 {
		return packetOther
	}
	return kindH265((b[0]>>1)&0x3F, b[2])
}

func kindH265(naluType, next byte) int {
	switch {
	case naluType >= 16 && naluType <= 21: // BLA, IDR, CRA
		if next&0x80 != 0 {
			return packetKey
		}
	case naluType == h265.NALUTypeVPS, naluType == h265.NALUTypeSPS, naluType == h265.NALUTypePPS,
		naluType == 35, naluType == h265.NALUTypePrefixSEI:
		return packetSets
	}
	return packetOther
}

// kindUnits: a packet of several units, each after its size in two bytes. It is a keyframe's
// start when one of them is, and sets when all of them are.
func kindUnits(b []byte, kind func([]byte) int) int {
	found := packetSets
	for len(b) > 2 {
		size := int(b[0])<<8 | int(b[1])
		if size == 0 || 2+size > len(b) {
			return packetOther
		}
		switch kind(b[2 : 2+size]) {
		case packetKey:
			return packetKey
		case packetOther:
			found = packetOther
		}
		b = b[2+size:]
	}
	return found
}
