package kind

import (
	"github.com/pennane/pennanen.dev/apps/log/internal/record/reading"
	"testing"
)

func TestNoKindHasDismissedAsAStatus(t *testing.T) {
	for _, k := range All() {
		if k.HasStatus(Dismissed) {
			t.Errorf("%s lists dismissed as a status", k.Name)
		}
	}
}

func TestEveryPictureHasAShapeAndOnlyPicturesDo(t *testing.T) {
	for _, k := range All() {
		for _, f := range k.Fields {
			if (f.Type == Picture) != (f.Shape != NoShape) {
				t.Errorf("%s.%s is %s with shape %q", k.Name, f.Name, f.Type, f.Shape)
			}
		}
	}
}

func TestEveryTakeSourceCanBeRead(t *testing.T) {
	for _, k := range All() {
		for _, take := range k.Takes {
			if !reading.Reads(take.Source) {
				t.Errorf("%s takes from %s, which nothing reads", k.Name, take.Source)
			}
		}
	}
}

func TestBucketFloorsRiseAndOnlyIntsHaveThem(t *testing.T) {
	for _, k := range All() {
		for _, f := range k.Fields {
			if len(f.Buckets) == 0 {
				continue
			}
			if f.Type != Int {
				t.Errorf("%s.%s is %s with buckets", k.Name, f.Name, f.Type)
			}
			for i := 1; i < len(f.Buckets); i++ {
				if f.Buckets[i] <= f.Buckets[i-1] {
					t.Errorf("%s.%s buckets do not rise: %v", k.Name, f.Name, f.Buckets)
				}
			}
		}
	}
}
