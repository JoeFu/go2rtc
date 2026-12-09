package mp4

import (
	"encoding/base64"
	"strings"

	"github.com/AlexxIT/go2rtc/pkg/core"
	"github.com/AlexxIT/go2rtc/pkg/h264"
	"github.com/AlexxIT/go2rtc/pkg/h264/annexb"
	"github.com/AlexxIT/go2rtc/pkg/h265"
)

// hasSets says whether a video codec names its parameter sets (they came with the SDP).
// A camera that sends them only in the stream, before each keyframe, names none.
func hasSets(codec *core.Codec) bool {
	switch codec.Name {
	case core.CodecH264:
		sps, pps := h264.GetParameterSet(codec.FmtpLine)
		return len(sps) != 0 && len(pps) != 0
	case core.CodecH265:
		vps, sps, pps := h265.GetParameterSet(codec.FmtpLine)
		return len(vps) != 0 && len(sps) != 0 && len(pps) != 0
	}
	return true
}

// addSets gives the codec the parameter sets of this keyframe (its units each after their
// size), when it has all of them. Without them the init segment is made of sets that are not
// the picture's: a decoder that goes by the init segment alone cannot play it.
func addSets(codec *core.Codec, keyframe []byte) {
	switch codec.Name {
	case core.CodecH264:
		var sps, pps []byte
		for b := keyframe; ; {
			size := annexb.AVCCNALUSize(b)
			if size == 0 {
				break
			}
			switch h264.NALUType(b) {
			case h264.NALUTypeSPS:
				if sps == nil {
					sps = b[4:size]
				}
			case h264.NALUTypePPS:
				if pps == nil {
					pps = b[4:size]
				}
			}
			b = b[size:]
		}
		if sps != nil && pps != nil {
			value := base64.StdEncoding.EncodeToString(sps) + "," + base64.StdEncoding.EncodeToString(pps)
			codec.FmtpLine = withParam(codec.FmtpLine, "sprop-parameter-sets", value)
		}

	case core.CodecH265:
		var vps, sps, pps []byte
		for b := keyframe; ; {
			size := annexb.AVCCNALUSize(b)
			if size == 0 {
				break
			}
			switch h265.NALUType(b) {
			case h265.NALUTypeVPS:
				if vps == nil {
					vps = b[4:size]
				}
			case h265.NALUTypeSPS:
				if sps == nil {
					sps = b[4:size]
				}
			case h265.NALUTypePPS:
				if pps == nil {
					pps = b[4:size]
				}
			}
			b = b[size:]
		}
		if vps != nil && sps != nil && pps != nil {
			codec.FmtpLine = withParam(codec.FmtpLine, "sprop-vps", base64.StdEncoding.EncodeToString(vps))
			codec.FmtpLine = withParam(codec.FmtpLine, "sprop-sps", base64.StdEncoding.EncodeToString(sps))
			codec.FmtpLine = withParam(codec.FmtpLine, "sprop-pps", base64.StdEncoding.EncodeToString(pps))
		}
	}
}

// withParam sets one parameter of an fmtp line, in place of what it had under that name.
func withParam(fmtp, name, value string) string {
	var params []string
	for _, param := range strings.Split(fmtp, ";") {
		if param = strings.TrimSpace(param); param != "" && !strings.HasPrefix(param, name+"=") {
			params = append(params, param)
		}
	}
	return strings.Join(append(params, name+"="+value), ";")
}
