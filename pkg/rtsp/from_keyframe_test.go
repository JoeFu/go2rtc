package rtsp

import (
	"testing"

	"github.com/AlexxIT/go2rtc/pkg/core"
	"github.com/pion/rtp"
	"github.com/stretchr/testify/require"
)

func passed(codec *core.Codec, payloads ...[]byte) (got [][]byte) {
	handler := fromKeyframe(codec, func(packet *rtp.Packet) {
		got = append(got, packet.Payload)
	})
	for _, payload := range payloads {
		handler(&rtp.Packet{Payload: payload})
	}
	return
}

func TestFromKeyframeH264(t *testing.T) {
	codec := &core.Codec{Name: core.CodecH264, ClockRate: 90000, PayloadType: 96}

	var (
		slice    = []byte{0x41, 0x9A, 0x00}       // a picture that needs earlier ones
		fuMiddle = []byte{0x7C, 0x05, 0x00}       // FU-A, the middle of a keyframe's slice
		sps      = []byte{0x67, 0x64, 0x00}       // SPS
		pps      = []byte{0x68, 0xEE, 0x3C}       // PPS
		idrLater = []byte{0x65, 0x00, 0x40}       // a keyframe's slice, not its first
		fuStart  = []byte{0x7C, 0x85, 0x88, 0x84} // FU-A, the start of a keyframe's first slice
		fuEnd    = []byte{0x7C, 0x45, 0x00}       // FU-A, its end
		stap     = []byte{0x78, 0, 2, 0x67, 0x64, 0, 2, 0x68, 0xEE, 0, 2, 0x65, 0x88}
		stapSets = []byte{0x78, 0, 2, 0x67, 0x64, 0, 2, 0x68, 0xEE}
	)

	// What came before the keyframe is not passed, its parameter sets are, in their order.
	got := passed(codec, slice, fuMiddle, sps, pps, fuStart, fuEnd, slice)
	require.Equal(t, [][]byte{sps, pps, fuStart, fuEnd, slice}, got)

	// Sets that a keyframe did not follow are let go: cameras repeat them between pictures.
	got = passed(codec, sps, pps, slice, sps, pps, idrLater, slice)
	require.Empty(t, got)

	// A keyframe's later slice does not open: its first was missed.
	got = passed(codec, idrLater, idrLater, slice)
	require.Empty(t, got)

	// Several units in one packet.
	got = passed(codec, slice, stapSets, slice, stap, slice)
	require.Equal(t, [][]byte{stap, slice}, got)
	got = passed(codec, stapSets, fuStart)
	require.Equal(t, [][]byte{stapSets, fuStart}, got)
}

func TestFromKeyframeH265(t *testing.T) {
	codec := &core.Codec{Name: core.CodecH265, ClockRate: 90000, PayloadType: 96}

	var (
		trail    = []byte{0x02, 0x01, 0xD0, 0x00}       // TRAIL_R
		vps      = []byte{0x40, 0x01, 0x0C, 0x01}       // VPS
		sps      = []byte{0x42, 0x01, 0x01, 0x01}       // SPS
		pps      = []byte{0x44, 0x01, 0xC1, 0x72}       // PPS
		fuStart  = []byte{0x62, 0x01, 0x93, 0xAF, 0x00} // FU, the start of IDR_W_RADL's first slice
		fuMiddle = []byte{0x62, 0x01, 0x13, 0x00, 0x00} // FU, its middle
		fuEnd    = []byte{0x62, 0x01, 0x53, 0x00, 0x00} // FU, its end
		idrLater = []byte{0x26, 0x01, 0x20, 0x00}       // IDR_W_RADL, not the picture's first slice
		cra      = []byte{0x2A, 0x01, 0xAF, 0x00}       // CRA_NUT, the first slice
		ap       = []byte{0x60, 0x01, 0, 4, 0x40, 0x01, 0x0C, 0x01, 0, 4, 0x26, 0x01, 0xAF, 0x00}
	)

	got := passed(codec, trail, fuMiddle, fuEnd, vps, sps, pps, fuStart, fuMiddle, fuEnd, trail)
	require.Equal(t, [][]byte{vps, sps, pps, fuStart, fuMiddle, fuEnd, trail}, got)

	got = passed(codec, vps, sps, pps, trail, idrLater, trail)
	require.Empty(t, got)

	got = passed(codec, trail, cra, trail)
	require.Equal(t, [][]byte{cra, trail}, got)

	got = passed(codec, trail, ap, trail)
	require.Equal(t, [][]byte{ap, trail}, got)
}

func TestFromKeyframeWholePictures(t *testing.T) {
	// A source that gives whole pictures, each unit after its size (a Mi Home camera's).
	codec := &core.Codec{Name: core.CodecH265, ClockRate: 90000, PayloadType: core.PayloadTypeRAW}

	var (
		trail = []byte{0, 0, 0, 3, 0x02, 0x01, 0xD0}
		idr   = []byte{0, 0, 0, 3, 0x40, 0x01, 0x0C, 0, 0, 0, 3, 0x26, 0x01, 0xAF}
	)

	got := passed(codec, trail, trail, idr, trail)
	require.Equal(t, [][]byte{idr, trail}, got)
}

func TestFromKeyframeLeavesSoundAlone(t *testing.T) {
	codec := &core.Codec{Name: core.CodecOpus, ClockRate: 48000, PayloadType: 97}
	got := passed(codec, []byte{0x78, 0x01}, []byte{0x78, 0x02})
	require.Len(t, got, 2)
}
