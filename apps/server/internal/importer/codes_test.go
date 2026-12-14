package importer

import (
	"errors"
	"fmt"
	"testing"
)

func TestReasonCoded(t *testing.T) {
	for reason, code := range map[string]string{
		reasonSystemFiles: "skip.systemFiles", reasonNoDestination: "skip.noDestination", reasonIndexPages: "skip.indexPages",
		reasonPhotosOff: "skip.photosOff", reasonPhotosTrash: "skip.photosTrash", reasonDriveOff: "skip.driveOff", reasonLinks: "skip.links",
	} {
		if c, ok := reasonCoded(reason); !ok || c.Code != code {
			t.Errorf("%q = %+v, %v", reason, c, ok)
		}
	}
	c, ok := reasonCoded("Gmail" + reasonNotImported)
	if !ok || c.Code != "skip.product" || c.Params["product"] != "Gmail" {
		t.Errorf("product reason: %+v %v", c, ok)
	}
	if _, ok := reasonCoded("something else"); ok {
		t.Error("an unknown reason has no code")
	}
}

func TestWarnKeepsCodesParallelToTextAndDedups(t *testing.T) {
	r := &run{}
	r.warn("archives.kept", nil, "the archives were kept")
	r.warn("archives.kept", nil, "the archives were kept")
	r.warn("album.notCreated", map[string]any{"album": "Trip"}, `the album "Trip" was not created`)
	if len(r.warnings) != 2 || len(r.warnCodes) != 2 || r.warnCodes[1].Code != "album.notCreated" || r.warnCodes[1].Params["album"] != "Trip" {
		t.Fatalf("%v %+v", r.warnings, r.warnCodes)
	}
}

func TestFailureOfKeepsTheCodeOfAWrappedError(t *testing.T) {
	err := fmt.Errorf("run: %w", errTooManyErrors)
	if f := failureOf(err); f == nil || f.Code != CodeTooManyErrors || f.Params == nil {
		t.Fatalf("too many errors: %+v", f)
	}
	room := withCode(errors.New("not enough room"), CodeNotEnoughRoom, map[string]any{"space": "Photos", "needed": int64(10), "free": int64(2)})
	if f := failureOf(room); f == nil || f.Code != CodeNotEnoughRoom || f.Params["space"] != "Photos" {
		t.Fatalf("not enough room: %+v", f)
	}
	if !errors.Is(room, errors.Unwrap(room)) || room.Error() != "not enough room" {
		t.Fatalf("a coded error keeps the text and the cause: %v", room)
	}
	if f := failureOf(errors.New("plain")); f != nil {
		t.Fatalf("a plain error has no code: %+v", f)
	}
}
