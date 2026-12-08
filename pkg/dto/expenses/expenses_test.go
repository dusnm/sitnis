package expenses

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"sitnis/pkg/models"
)

func TestOwnerAndAddedBy(t *testing.T) {
	owner, adder := models.NewID(), models.NewID()

	// owner_id is optional on a create; a malformed one is refused.
	r := CreateRequest{IssuedAt: "2026-11-25T18:30:52Z", Total: 100, Merchant: "Pekara", OwnerID: owner.String()}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}

	if e, err := r.ToModel(); err != nil || e.OwnerID != owner {
		t.Fatalf("ToModel = %+v, %v", e, err)
	}

	r.OwnerID = ""
	if e, _ := r.ToModel(); e.OwnerID.Valid {
		t.Fatalf("no owner: %v", e.OwnerID)
	}

	r.OwnerID = "milica"
	if err := r.Validate(); err == nil || !strings.Contains(err.Error(), "owner_id") {
		t.Fatalf("bad owner: %v", err)
	}

	if err := (SetOwnerRequest{}).Validate(); err == nil {
		t.Fatal("SetOwnerRequest without an owner")
	}

	// added_by is in the response, and absent once its user is gone.
	e := models.Expense{ID: models.NewID(), OwnerID: owner, AddedBy: adder, IssuedAt: time.Now()}
	b, _ := json.Marshal(FromModel(e))
	if !strings.Contains(string(b), `"added_by":"`+adder.String()+`"`) {
		t.Fatalf("response %s", b)
	}

	e.AddedBy.Valid = false
	if b, _ = json.Marshal(FromModel(e)); strings.Contains(string(b), "added_by") {
		t.Fatalf("response without an adder %s", b)
	}
}
