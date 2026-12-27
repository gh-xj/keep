package store

import (
	"errors"
	"testing"
)

func TestPointerOnADiskThatIsAway(t *testing.T) {
	err := Pointer{Where: "/Volumes/no such disk/a.img"}.look(false)
	if !errors.Is(err, errAway.Err) || !errors.As(err, new(ErrUnreached)) {
		t.Fatal(err)
	}
	if err := (Pointer{Where: "/no such folder/a.img"}).look(false); !errors.Is(err, errMoved) {
		t.Fatal(err)
	}
}
