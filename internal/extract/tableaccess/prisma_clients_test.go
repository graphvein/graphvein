package tableaccess

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
)

const prismaPackagesRoot = "../../../testdata/fixtures/table-access-prisma-packages"

// TestPrismaPackages reads the clients of other packages (row CT-R4) and
// nothing else: which function reaches which table, how, and how sure.
func TestPrismaPackages(t *testing.T) {
	out := Link(loadRoot(t, prismaPackagesRoot))
	assumes := map[[3]string][]string{}
	for owner, attributes := range out.Attributes {
		list, _ := attributes["table_access"].([]Access)
		for _, a := range list {
			assumes[[3]string{owner, a.Kind, a.Target}] = a.Assumes
		}
	}
	short := func(identity string) string {
		_, file, name, err := contract.ParseIdentity(identity)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimPrefix(file[strings.LastIndex(file, "/")+1:]+" "+name, "schema.prisma ")
	}
	got := []string{}
	for _, e := range out.Edges {
		got = append(got, fmt.Sprintf("%s %s %s %v %s", short(e.Source), e.Kind, short(e.Target), e.Confidence, strings.Join(assumes[[3]string{e.Source, e.Kind, e.Target}], ",")))
	}
	sort.Strings(got)
	want := []string{
		"handed.ts context reads_table Note 0.6 TA-V3a,TA-V6",
		"handed.ts handedTransaction writes_table User 0.6 TA-V3a,TA-V6",
		"handed.ts parameter reads_table User 0.6 TA-V3a,TA-V6",
		"handed.ts transaction writes_table Note 0.6 TA-V3a,TA-V6",
		"handed.ts transactionMember writes_table Note 0.6 TA-V3a,TA-V6",
		"handed.ts unpacked reads_table User 0.6 TA-V3a,TA-V6",
		"notes.ts alias reads_table Note 0.9 TA-V3a",
		"notes.ts imported writes_table Note 0.9 TA-V3a",
		"notes.ts inTransaction writes_table Note 0.9 TA-V3a",
		"notes.ts namespace reads_table Note 0.9 TA-V3a",
		"notes.ts raw reads_table Note 0.9 TA-V1,TA-V3a",
		"notes.ts relation reads_table Note 0.9 TA-V3a",
		"notes.ts relation reads_table User 0.9 TA-V3a",
		"own.ts shared reads_table Note 0.9 TA-V3a",
		"run.ts both writes_table Invoice 0.9 TA-V3a",
		"run.ts both writes_table Note 0.9 TA-V3a",
		"values.ts defaultValue reads_table User 0.9 TA-V3a",
		"values.ts extended reads_table Note 0.9 TA-V3a",
		"values.ts fromAnotherFile reads_table Note 0.9 TA-V3a",
		"values.ts givenLater reads_table Note 0.9 TA-V3a",
		"values.ts member reads_table User 0.9 TA-V3a",
		"values.ts read reads_table Note 0.9 TA-V3a",
		"values.ts renamed reads_table User 0.9 TA-V3a",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// `web` misses no schema; `api` also calls models on values that are not read.
	if got := strings.Join(out.PrismaClients, " "); got != "jobs web" {
		t.Errorf("packages without a missing schema: %q", got)
	}
}

// TestPrismaMayMake: the files that are not parsed for a client give none.
func TestPrismaMayMake(t *testing.T) {
	in := loadRoot(t, prismaPackagesRoot)
	gated, all := newPrismaValues(in), newPrismaValues(in)
	defer gated.close()
	defer all.close()
	clients, left := 0, 0
	for file, f := range in.TypeScript {
		all.makes[file] = true
		if !gated.mayMake(file) {
			left++
		}
		names := []string{defaultValue}
		for name := range f.Exports {
			names = append(names, name)
		}
		if f.Routes != nil && len(f.Routes.Scopes) > 0 {
			for name := range f.Routes.Scopes[0].Bindings {
				names = append(names, name)
			}
		}
		for _, name := range names {
			got, want := gated.exported(file, name), all.exported(file, name)
			if got != want {
				t.Errorf("%s#%s: %v, parsed %v", file, name, got, want)
			}
			if want {
				clients++
			}
		}
	}
	if clients == 0 || left == 0 {
		t.Errorf("%d clients, %d files left out: the fixture shows nothing", clients, left)
	}
}
