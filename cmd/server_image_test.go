package cmd

import "testing"

func TestDefaultServerImageUsesPublishedTag(t *testing.T) {
	originalVersion := version
	t.Cleanup(func() { version = originalVersion })

	tests := []struct {
		name    string
		version string
		want    string
	}{
		{name: "release", version: "2.6.0", want: "docker.io/omrieival/ktunnel:v2.6.0"},
		{name: "tagged release", version: "v2.6.0-rc1", want: "docker.io/omrieival/ktunnel:v2.6.0-rc1"},
		{name: "edge", version: "edge", want: "docker.io/omrieival/ktunnel:edge"},
		{name: "short SHA", version: "sha-0123456", want: "docker.io/omrieival/ktunnel:sha-0123456"},
		{name: "unstamped image", version: "dev", want: "docker.io/omrieival/ktunnel:latest"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			version = tt.version
			if got := defaultServerImage(); got != tt.want {
				t.Fatalf("defaultServerImage() = %q, want %q", got, tt.want)
			}
		})
	}
}
