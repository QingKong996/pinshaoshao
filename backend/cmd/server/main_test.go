package main

import "testing"

func TestMockServicesEnabled(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    bool
		wantErr bool
	}{
		{name: "disabled by default"},
		{name: "explicitly disabled", value: "false"},
		{name: "explicitly enabled", value: "true", want: true},
		{name: "invalid value", value: "maybe", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("MOCK_SERVICES_ENABLED", tt.value)
			got, err := mockServicesEnabled()
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %t", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("enabled = %t, want %t", got, tt.want)
			}
		})
	}
}
