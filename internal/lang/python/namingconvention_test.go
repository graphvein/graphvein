package python

import (
	"reflect"
	"testing"
)

// TestNamingConventionWrites covers the write forms (assignment,
// augmented assignment, subscript, method call, setattr) and the texts
// that are no write (a read, a keyword, a comment, a string).
func TestNamingConventionWrites(t *testing.T) {
	src := `from sqlmodel import SQLModel
import sqlalchemy as sa

meta = sa.MetaData(naming_convention={"uq": "uq_%(table_name)s"})
target_metadata = SQLModel.metadata
target_metadata.naming_convention = NAMING
meta.naming_convention["ix"] = "ix_%(column_0_label)s"
Base.metadata.naming_convention.update({"ck": "ck_%(constraint_name)s"})
meta.naming_convention |= {}
setattr(other_meta, "naming_convention", {})
get_meta().naming_convention = {}
print(meta.naming_convention)
x = meta.naming_convention == {}
# meta.naming_convention = {}
doc = "meta.naming_convention = {}"
`
	got := NamingConventionWrites([]byte(src))
	want := []NamingConventionWrite{
		{Line: 6, Receiver: "target_metadata"},
		{Line: 7, Receiver: "meta"},
		{Line: 8, Receiver: "Base.metadata"},
		{Line: 9, Receiver: "meta"},
		{Line: 11, Receiver: ""},
		{Line: 10, Receiver: "other_meta"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("writes:\n got %+v\nwant %+v", got, want)
	}
	if NamingConventionWrites([]byte("x = 1\n")) != nil {
		t.Fatal("a source without the name has writes")
	}
}
