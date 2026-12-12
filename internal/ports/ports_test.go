package ports

import (
	"reflect"
	"testing"
)

func TestPreferred(t *testing.T) {
	for remote, want := range map[int]int{80: 8080, 443: 8443, 22: 8022, 5432: 5432, 8080: 8080} {
		if got := Preferred(remote); got != want {
			t.Errorf("Preferred(%d) = %d, want %d", remote, got, want)
		}
	}
}

func TestAssign(t *testing.T) {
	busy := map[int]bool{5432: true}
	isFree := func(p int) bool { return !busy[p] }

	got := Assign([]Request{
		{Want: 8080},
		{Want: 8080},               // collides with the first → 8081
		{Want: 5432},               // in use on the machine → 5433
		{Want: 8081, Pinned: true}, // pinned wins over the auto-assigned one
		{Want: 9000},
	}, isFree)

	want := []int{8080, 8082, 5433, 8081, 9000}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Assign = %v, want %v", got, want)
	}
}
