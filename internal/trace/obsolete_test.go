package trace

import (
	"strings"
	"testing"
	"time"
)

func TestObsoleteLines(t *testing.T) {
	at := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	line := "- ~~**FR-004**: Orders ship in one parcel.~~ " + Tag(Superseded, "FR-012", "CLR-003", at)
	if line != "- ~~**FR-004**: Orders ship in one parcel.~~ **[OBSOLETE: superseded by FR-012 on 2026-12-08 — CLR-003]**" {
		t.Fatal(line)
	}
	spec := Doc{Text: "# S\n\n" + line + "\n- ~~**FR-005**: Vague.~~ **[OBSOLETE on 2026-12-08]**\n- **FR-012**: Partial shipments.\n"}
	items := Requirements(spec)
	if len(items) != 3 || items[0].Status != Superseded || items[0].SupersededBy != "FR-012" || items[0].Reason != "CLR-003" || items[0].Text != "Orders ship in one parcel." ||
		items[1].Status != Obsolete || items[2].Status != "" {
		t.Fatalf("%+v", items)
	}
	// struck through by hand: the trace follows; put back: active again;
	// reworded: the earlier wording is kept
	var f File
	Merge(&f, Requirements(Doc{Text: "- **FR-004**: Orders ship in one parcel.\n"}), at)
	Merge(&f, items[:1], at.Add(time.Hour))
	if it := f.Items[0]; it.Status != Superseded || it.Active() || it.Version != 1 {
		t.Fatalf("%+v", it)
	}
	Merge(&f, Requirements(Doc{Text: "- **FR-004**: Orders ship in two parcels.\n"}), at.Add(2*time.Hour))
	if it := f.Items[0]; it.Status != "" || it.Version != 2 || len(it.Prior) != 1 || it.Prior[0].Text != "Orders ship in one parcel." || it.Prior[0].Version != 1 {
		t.Fatalf("%+v", it)
	}
	if _, err := f.Propose(Proposal{Item: "FR-004", Reason: ""}); err == nil || !strings.Contains(err.Error(), "reason") {
		t.Fatal(err)
	}
	if _, _, err := f.DecideProposal("P-9", true, "Pat", "", at); err == nil {
		t.Fatal("decided a missing proposal")
	}
}
