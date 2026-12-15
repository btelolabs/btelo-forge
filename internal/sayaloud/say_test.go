package sayaloud

import (
	"encoding/binary"
	"testing"
)

func TestPickFindsAVoiceOfTheLanguage(t *testing.T) {
	voices := []Voice{{ID: "a", Lang: "en-GB"}, {ID: "b", Lang: "en-US"}, {ID: "c", Lang: "zh-CN"}, {ID: "d", Lang: "ja-JP"}}
	for _, c := range []struct{ lang, want string }{
		{"en-US", "b"}, {"en", "a"}, {"EN-us", "b"}, {"zh-Hans", "c"}, {"zh_TW", "c"}, {"ja", "d"}, {"ko", ""}, {"", ""},
	} {
		if got := Pick(voices, c.lang); got != c.want {
			t.Errorf("Pick(%q) = %q, want %q", c.lang, got, c.want)
		}
	}
	if v, ok := Find(voices, "c"); !ok || v.Lang != "zh-CN" {
		t.Fatal("Find")
	}
	if _, ok := Find(voices, "nope"); ok {
		t.Fatal("found a voice there is not")
	}
}

func TestSpeedsStayWithinBounds(t *testing.T) {
	for _, c := range []struct{ in, want float64 }{{0, 1}, {-1, 1}, {0.1, MinSpeed}, {1.3, 1.3}, {9, MaxSpeed}} {
		if got := clampSpeed(c.in); got != c.want {
			t.Errorf("clampSpeed(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}

// wavFile is a WAVE file of 16-bit samples, with a chunk before its sound that a reader must step over.
func wavFile(rate, channels int, samples ...int16) []byte {
	var data []byte
	for _, v := range samples {
		data = binary.LittleEndian.AppendUint16(data, uint16(v))
	}
	f := []byte("RIFF\x00\x00\x00\x00WAVE")
	f = append(f, "fmt "...)
	f = binary.LittleEndian.AppendUint32(f, 16)
	f = binary.LittleEndian.AppendUint16(f, 1)
	f = binary.LittleEndian.AppendUint16(f, uint16(channels))
	f = binary.LittleEndian.AppendUint32(f, uint32(rate))
	f = binary.LittleEndian.AppendUint32(f, uint32(rate*2*channels))
	f = binary.LittleEndian.AppendUint16(f, uint16(2*channels))
	f = binary.LittleEndian.AppendUint16(f, 16)
	f = append(f, "LIST"...)
	f = binary.LittleEndian.AppendUint32(f, 3)
	f = append(f, 'a', 'b', 'c', 0) // odd, so padded
	f = append(f, "data"...)
	f = binary.LittleEndian.AppendUint32(f, uint32(len(data)))
	return append(f, data...)
}

func TestWaveFilesAreReadAtTheRateOfRender(t *testing.T) {
	// Already at Rate, one channel: as it is.
	got, err := waveSamples(wavFile(Rate, 1, 1, -2, 300))
	if err != nil || len(got) != 6 || int16(binary.LittleEndian.Uint16(got[4:])) != 300 {
		t.Fatalf("%v %v", got, err)
	}
	// Two channels at twice the rate: mixed, and every other sample.
	got, err = waveSamples(wavFile(2*Rate, 2, 100, 300, 100, 300, 1000, 3000, 1000, 3000))
	if err != nil || len(got) != 4 || int16(binary.LittleEndian.Uint16(got)) != 200 || int16(binary.LittleEndian.Uint16(got[2:])) != 2000 {
		t.Fatalf("%v %v", got, err)
	}
	if _, err := waveSamples([]byte("RIFF....AVI ")); err == nil {
		t.Fatal("read a file that is not WAVE")
	}
	// Resampling up draws between neighbours.
	up := Resample(wavFile(1, 1, 0, 100)[44+12:], 1, 2)
	if len(up) != 8 || int16(binary.LittleEndian.Uint16(up[2:])) != 50 {
		t.Fatalf("%v", up)
	}
}

func TestTheVoicesSayListsAreRead(t *testing.T) {
	out := []byte("Alex                en_US    # Most people recognize me by my voice.\n" +
		"Bad News            en_US    # The light you see at the end of the tunnel is the headlamp of a fast approaching train.\n" +
		"Eddy (Chinese (China mainland)) zh_CN    # 你好！我叫Eddy。\n" +
		"not a voice line\n")
	got := parseSayVoices(out)
	want := []Voice{{"Alex", "Alex", "en-US"}, {"Bad News", "Bad News", "en-US"}, {"Eddy (Chinese (China mainland))", "Eddy (Chinese (China mainland))", "zh-CN"}}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: %+v, want %+v", i, got[i], want[i])
		}
	}
}
