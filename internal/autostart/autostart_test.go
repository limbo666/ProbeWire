package autostart

import "testing"

func TestCommandValueQuotesPath(t *testing.T) {
	got := CommandValue(`E:\Dev Temp\probewire\dist\probewire.exe`)
	want := `"E:\Dev Temp\probewire\dist\probewire.exe" --tray`
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
