package mp4

import (
	"bytes"
	"encoding/base64"
	"sync"
	"testing"
	"time"

	"github.com/AlexxIT/go2rtc/pkg/core"
	"github.com/pion/rtp"
	"github.com/stretchr/testify/require"
)

// writes keeps each Write apart, as a WebSocket does.
type writes struct {
	mu    sync.Mutex
	parts [][]byte
}

func (w *writes) Write(b []byte) (int, error) {
	w.mu.Lock()
	w.parts = append(w.parts, bytes.Clone(b))
	w.mu.Unlock()
	return len(b), nil
}

func (w *writes) wait(t *testing.T, n int) [][]byte {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		w.mu.Lock()
		parts := w.parts
		w.mu.Unlock()
		if len(parts) >= n {
			return parts
		}
	}
	t.Fatalf("not %d writes in time", n)
	return nil
}

func unit(b ...byte) []byte {
	return append([]byte{0, 0, 0, byte(len(b))}, b...)
}

var (
	// A recorder's camera: 1280x720, Main profile. Its SDP names no parameter sets.
	sps = []byte{0x27, 0x4d, 0x60, 0x20, 0x89, 0x8d, 0x50, 0x28, 0x02, 0xdd, 0x08, 0x00, 0x00, 0x03, 0x00, 0x08, 0x00, 0x00, 0x03, 0x01, 0x40, 0x20}
	pps = []byte{0x28, 0xee, 0x3c, 0x80}
	// What go2rtc writes when it knows none: 128x96, Baseline.
	placeholder = []byte{0x67, 0x42, 0x00, 0x0a, 0xf8, 0x41, 0xa2}
)

func consumer(t *testing.T, fmtp string) (*Consumer, *core.Receiver) {
	t.Helper()
	media := &core.Media{Kind: core.KindVideo, Direction: core.DirectionSendonly}
	codec := &core.Codec{Name: core.CodecH264, ClockRate: 90000, PayloadType: core.PayloadTypeRAW, FmtpLine: fmtp}
	track := core.NewReceiver(media, codec)
	cons := NewConsumer(nil)
	require.NoError(t, cons.AddTrack(media, codec, track))
	return cons, track
}

func TestInitTakesParameterSetsFromTheKeyframe(t *testing.T) {
	cons, track := consumer(t, "packetization-mode=1")
	out := &writes{}
	go cons.WriteTo(out)
	defer cons.Stop()

	slice := unit(0x21, 0xe0, 0x02)
	keyframe := append(append(unit(sps...), unit(pps...)...), unit(0x25, 0xb8, 0x00)...)

	// Nothing is written before a keyframe, the init segment neither.
	for i := 0; i < 3; i++ {
		track.Input(&rtp.Packet{Header: rtp.Header{Timestamp: uint32(i) * 3600}, Payload: slice})
	}
	time.Sleep(50 * time.Millisecond)
	out.mu.Lock()
	require.Empty(t, out.parts)
	out.mu.Unlock()

	// The keyframe, later than WriteTo by any margin, brings the sets.
	for i := 3; ; i++ {
		track.Input(&rtp.Packet{Header: rtp.Header{Timestamp: uint32(i) * 3600}, Payload: keyframe})
		time.Sleep(20 * time.Millisecond)
		out.mu.Lock()
		n := len(out.parts)
		out.mu.Unlock()
		if n >= 2 || i > 50 {
			break
		}
	}

	parts := out.wait(t, 2)
	init := parts[0]
	require.True(t, bytes.Contains(init, []byte("moov")) && bytes.Contains(init, []byte("avcC")))
	require.True(t, bytes.Contains(init, sps), "the init segment has the picture's own SPS")
	require.True(t, bytes.Contains(init, pps))
	require.False(t, bytes.Contains(init, placeholder))
	// 1280x720 in the sample entry, not the placeholder's 128x96.
	at := bytes.Index(init, []byte("avc1"))
	require.Equal(t, []byte{0x05, 0x00, 0x02, 0xd0}, init[at+4+24:at+4+28])
	// The keyframe follows its init segment.
	require.True(t, bytes.Contains(parts[1], []byte("moof")))
}

func TestAddSetsH265(t *testing.T) {
	// 640x360, from an encoder; the SDP named none of them.
	vps := []byte{0x40, 0x01, 0x0c, 0x01, 0xff, 0xff, 0x01, 0x60, 0x00, 0x00, 0x03, 0x00, 0x90, 0x00, 0x00, 0x03, 0x00, 0x00, 0x03, 0x00, 0x3f, 0x95, 0x98, 0x09}
	sps := []byte{0x42, 0x01, 0x01, 0x01, 0x60, 0x00, 0x00, 0x03, 0x00, 0x90, 0x00, 0x00, 0x03, 0x00, 0x00, 0x03, 0x00, 0x3f, 0xa0, 0x05, 0x02, 0x01, 0x69, 0x65, 0x95, 0x9a, 0x49, 0x32, 0xbc, 0x05, 0xa0, 0x20, 0x00, 0x00, 0x03, 0x00, 0x20, 0x00, 0x00, 0x03, 0x03, 0x21}
	pps := []byte{0x44, 0x01, 0xc1, 0x72, 0xb4, 0x62, 0x40}

	codec := &core.Codec{Name: core.CodecH265, ClockRate: 90000}
	require.False(t, hasSets(codec))

	// A keyframe without all three leaves the codec as it was.
	addSets(codec, append(unit(vps...), unit(0x26, 0x01, 0xaf)...))
	require.False(t, hasSets(codec))

	addSets(codec, append(append(append(unit(vps...), unit(sps...)...), unit(pps...)...), unit(0x26, 0x01, 0xaf)...))
	require.True(t, hasSets(codec))

	muxer := &Muxer{}
	muxer.AddTrack(codec)
	init, err := muxer.GetInit()
	require.NoError(t, err)
	require.True(t, bytes.Contains(init, sps))
	at := bytes.Index(init, []byte("stsd")) + 4 + 8 + 4 // to the sample entry's name
	require.Equal(t, []byte{0x02, 0x80, 0x01, 0x68}, init[at+4+24:at+4+28])
}

func TestInitIsWrittenAtOnceWhenTheSetsAreKnown(t *testing.T) {
	fmtp := "packetization-mode=1;sprop-parameter-sets=" +
		base64.StdEncoding.EncodeToString(sps) + "," + base64.StdEncoding.EncodeToString(pps)
	cons, _ := consumer(t, fmtp)
	out := &writes{}
	go cons.WriteTo(out)
	defer cons.Stop()

	init := out.wait(t, 1)[0]
	require.True(t, bytes.Contains(init, sps))
}

func TestWithParam(t *testing.T) {
	require.Equal(t, "a=1", withParam("", "a", "1"))
	require.Equal(t, "b=2;a=1", withParam("a=0; b=2", "a", "1"))
}
