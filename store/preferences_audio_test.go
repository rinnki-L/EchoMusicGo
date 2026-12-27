package store

import "testing"

func TestPreferencesAudioOutputDeviceRoundTrip(t *testing.T) {
	st := openTemp(t)
	if err := st.UpdatePreferences(func(p *Preferences) error {
		p.AudioOutputDevice = "alsa_output.usb-headset"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	prefs, err := LoadPreferences(st)
	if err != nil {
		t.Fatal(err)
	}
	if prefs.AudioOutputDevice != "alsa_output.usb-headset" {
		t.Fatalf("audio_output_device=%q", prefs.AudioOutputDevice)
	}
	// 空串是合法值（跟随系统默认），可显式清空。
	if err := st.UpdatePreferences(func(p *Preferences) error {
		p.AudioOutputDevice = ""
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	prefs, _ = LoadPreferences(st)
	if prefs.AudioOutputDevice != "" {
		t.Fatalf("清空后仍为 %q", prefs.AudioOutputDevice)
	}
}
