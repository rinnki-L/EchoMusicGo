package services

import (
	"reflect"
	"testing"
)

func TestAudioFormatsFromProtocolInfo(t *testing.T) {
	cases := []struct {
		name string
		info string
		want []string
	}{
		{"empty", "", nil},
		{"unknown", "http-get:*:*:*", nil},
		{"mp3_flac", "http-get:*:audio/mpeg:*,http-get:*:audio/flac:*", []string{"mp3", "flac"}},
		{"with_ogg", "http-get:*:audio/ogg:*,http-get:*:audio/mpeg:*", []string{"mp3", "ogg"}},
		{"x_ogg", "http-get:*:audio/x-ogg:*", []string{"ogg"}},
		{"application_ogg", "http-get:*:application/ogg:*", []string{"ogg"}},
		{"opus", "http-get:*:audio/opus:*", []string{"ogg"}},
		{"x_opus", "http-get:*:audio/x-opus:*", []string{"ogg"}},
		{"case_insensitive", "HTTP-GET:*:AUDIO/MPEG:*", []string{"mp3"}},
		{"dedupe", "audio/mpeg,audio/mp3", []string{"mp3"}},
		{"wav", "http-get:*:audio/x-wav:*", []string{"wav"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := audioFormatsFromProtocolInfo(tc.info); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("formats=%v, want %v", got, tc.want)
			}
		})
	}
}
