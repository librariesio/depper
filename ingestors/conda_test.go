package ingestors

import "testing"

func TestCondaIngestor_Schedules(t *testing.T) {
	forge := NewConda(CondaForge).Schedule()
	main := NewConda(CondaMain).Schedule()
	if forge == main {
		t.Errorf("conda ingestors must not share a schedule, both are %q", forge)
	}
}
