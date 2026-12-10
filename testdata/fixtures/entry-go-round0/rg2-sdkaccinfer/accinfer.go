// Package sdkaccinfer (go-sdk startup check S1, API audit row GA-834;
// T104 second review RG2, A6): the generic AddTool infers the schemas of
// In and Out with jsonschema-go v0.4.3. In exactly any (the SDK's special
// case), and module struct types (or pointers to them) whose exported,
// not omitted fields are of the accepted kinds infer an object schema:
// every tool is served.
package sdkaccinfer

import (
	"context"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Mode is a module named type over a string.
type Mode string

// Label is an alias of a predeclared type.
type Label = string

// Inner is a nested module struct.
type Inner struct {
	N    int      `json:"n"`
	Tags []string `json:"tags,omitempty"`
}

// Wide uses every accepted field kind.
type Wide struct {
	B    bool              `json:"b,omitempty"`
	S    string            `json:"s,omitempty" jsonschema:"a description"`
	I    int               `json:"i,omitempty"`
	I8   int8              `json:"i8,omitempty"`
	I16  int16             `json:"i16,omitempty"`
	I32  int32             `json:"i32,omitempty"`
	I64  int64             `json:"i64,omitempty"`
	U    uint              `json:"u,omitempty"`
	U8   uint8             `json:"u8,omitempty"`
	U16  uint16            `json:"u16,omitempty"`
	U32  uint32            `json:"u32,omitempty"`
	U64  uint64            `json:"u64,omitempty"`
	UP   uintptr           `json:"up,omitempty"`
	By   byte              `json:"by,omitempty"`
	R    rune              `json:"r,omitempty"`
	F32  float32           `json:"f32,omitempty"`
	F64  float64           `json:"f64,omitempty"`
	A    any               `json:"a,omitempty"`
	E    interface{}       `json:"e,omitempty"`
	T    time.Time         `json:"t,omitempty"`
	Sl   []int             `json:"sl,omitempty"`
	Ar   [2]string         `json:"ar,omitempty"`
	Mp   map[string]*Inner `json:"mp,omitempty"`
	P    *float64          `json:"p,omitempty"`
	In   Inner             `json:"in,omitempty"`
	Ins  []*Inner          `json:"ins,omitempty"`
	M    Mode              `json:"m,omitempty"`
	L    Label             `json:"l,omitempty"`
	Skip chan int          `json:"-"`
	priv func()
}

// Result is the output type.
type Result struct {
	OK bool `json:"ok"`
}

func hWide(ctx context.Context, req *mcp.CallToolRequest, in Wide) (*mcp.CallToolResult, *Result, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "hWide"}}}, &Result{OK: true}, nil
}

func hPtr(ctx context.Context, req *mcp.CallToolRequest, in *Inner) (*mcp.CallToolResult, Result, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "hPtr"}}}, Result{OK: true}, nil
}

func hAny(ctx context.Context, req *mcp.CallToolRequest, in any) (*mcp.CallToolResult, any, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "hAny"}}}, nil, nil
}

// Serve registers the three accepted inference shapes.
func Serve(ctx context.Context, t mcp.Transport) {
	s := mcp.NewServer(&mcp.Implementation{Name: "accinfer", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "wide"}, hWide)
	mcp.AddTool(s, &mcp.Tool{Name: "ptr"}, hPtr)
	mcp.AddTool(s, &mcp.Tool{Name: "anyin"}, hAny)
	_ = s.Run(ctx, t)
}
