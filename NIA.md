# The `nia` branch

This is a fork of [AlexxIT/go2rtc](https://github.com/AlexxIT/go2rtc), kept for N.I.A, a home
server that uses go2rtc to play a house's cameras and to show them in Apple's Home app. N.I.A
builds its go2rtc from this branch.

- `master` is upstream's `master`, untouched.
- `nia` is an upstream release with the changes below on top. It is based on **v1.10.0**.

Everything here is MIT, as go2rtc is. The import path stays `github.com/AlexxIT/go2rtc`.

## What is different from upstream

| Change | Why | Upstream |
| --- | --- | --- |
| `homekit`: `manufacturer`, `model`, `serial_number`, `firmware` for each accessory | The Home app said "AlexxIT", "go2rtc" and go2rtc's version about every camera. Without these settings nothing changes. | not proposed |
| A build from a source archive says `<version>+dev.patched` | It said `1.10.0+dev.` with nothing after the dot. N.I.A reads this to know which build it runs. | not proposed |
| `xiaomi`: the cloud session is signed in again after a 401 | Mi Home cameras stopped connecting a few hours after go2rtc started, until it was started again. | pull request 2371 by zcmk123, open |
| `homekit`: a warning when a viewer gets no picture or no preview image | The server returned without a word at any log level, and the Home app showed nothing. | not proposed |
| `opus`: a packet sent to a HomeKit viewer is stamped with the time it holds; packets of 40 ms when the viewer asks for them | Every packet was stamped as 20 ms. A camera's own Opus in packets of 40 ms (Xiaomi) reached the Home app at half speed, which plays as no sound. A viewer asking for anything but 20 or 60 ms got the packets on the 48 kHz clock. | not proposed |
| `homekit`: one line at `info` with what each viewer asks for (picture size, frame rate, bitrate; sound channels, rate, packet time) | When the Home app shows no picture or plays no sound, what it asked for is the first thing to know, and nothing said it. | not proposed |
| `homekit`: `image` for an accessory, the stream its stills are taken from | A still was a keyframe of what the accessory plays. Where ffmpeg makes that picture, every still started a whole conversion, for every camera on the Home app's first screen every ten seconds, and the still was the conversion's first picture. Without the setting nothing changes. | not proposed |
| `rtsp` server: `?start=keyframe` sends a viewer nothing of a picture before the first slice of a keyframe (the parameter sets right before it go with it) | A viewer that joins between two keyframes gets pictures it cannot decode. FFmpeg before 8.0 decodes an H.265 one anyway, against a grey picture, and what it then makes H.264 of is grey: the Home app's stills and the first seconds of its live view were. Without the parameter nothing changes. | not proposed |
| `mp4`, `mse`, `hls`: the init segment takes the parameter sets from the first keyframe when the SDP names none | A camera that sends its parameter sets only in the stream (a recorder's channels do) got an init segment of placeholder sets, a 128x96 Baseline picture. Browsers that read the sets in the stream play it; WebKit on iOS sets its decoder up from the init segment and fails with "Media failed to decode". A track whose SDP names its sets is handled as before. | not proposed |

A change leaves this list when upstream has it.

## Rules

- A change goes in only for something a person using N.I.A ran into, or for a feature N.I.A
  uses. What N.I.A can do by writing go2rtc's configuration is done there instead.
- Someone else's change (an open pull request upstream) is read in full before it is taken, is
  one commit with its author as the commit's author, and says where it came from.
- `nia` is never rebased or force-pushed: N.I.A's build names a commit of it. A new upstream
  release is **merged** into `nia` (`git merge v1.11.0`), and the table above is gone through
  again: what upstream now has is dropped in the merge.
- N.I.A's build names the commit it is made from and checks the digest of that commit's
  source archive; the build's files say which commit it was. No tags are needed for that, and
  none are made here that start with `v`: upstream's release workflow starts on those.

## Checking a change

```sh
go build -buildvcs=false -trimpath -o go2rtc . && ./go2rtc -version   # …+dev.patched
go vet ./internal/homekit/ ./internal/xiaomi/ ./pkg/xiaomi/...
go test ./internal/homekit/... ./pkg/hap/... ./pkg/opus/ ./pkg/rtsp/ ./pkg/mp4/ ./internal/xiaomi/... ./pkg/xiaomi/...
```

N.I.A's own build then runs this go2rtc in a virtual machine with a camera that is not H.264,
shows it in HomeKit through N.I.A, pairs a second go2rtc as the HomeKit controller and reads
what it receives: H.264 and Opus, or the build fails.
