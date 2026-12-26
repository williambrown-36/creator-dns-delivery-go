package main

import "testing"

func TestChooseRecordModelsCreatorVerificationRecords(t *testing.T) {
	tests := []struct{ name, content, want string }{
		{"delivery.creator.example", "downloads.example.net", "CNAME"},
		{"_delivery.creator.example", "downloads.example.net", "CNAME"},
		{"_subscribers.creator.example", "creator-subscriber=v1", "TXT"},
	}
	for _, tt := range tests {
		got := chooseRecord(tt.name, tt.content)
		if got.RecordType != tt.want {
			t.Errorf("chooseRecord(%q) = %q, want %q", tt.name, got.RecordType, tt.want)
		}
		if got.TTL != 300 {
			t.Errorf("chooseRecord(%q) TTL = %d, want 300", tt.name, got.TTL)
		}
	}
}
